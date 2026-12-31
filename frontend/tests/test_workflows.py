"""Run after npm run build with python3 tests/test_workflows.py.

Requires Python Playwright and Chromium. All HTTP responses are local fixtures.
"""
import shutil
import unittest
from pathlib import Path
from urllib.parse import parse_qs, quote, urlparse

from playwright.sync_api import expect, sync_playwright


DIST = Path(__file__).resolve().parents[1] / "dist"
ORIGIN = "http://panel.invalid"
NODE = {"id": 3, "name": "shared", "protocol": "vless", "enabled": True, "port": "10086"}
ADVANCED = "AND,((DOMAIN,example.org),(NETWORK,TCP)),DIRECT"


class PanelTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        expect.set_options(timeout=45000)
        cls.pw = sync_playwright().start()
        cls.browser = cls.pw.chromium.launch(headless=True, executable_path=shutil.which("chromium"))

    @classmethod
    def tearDownClass(cls):
        cls.browser.close()
        cls.pw.stop()

    def setUp(self):
        self.page = self.browser.new_page(locale="en-US", viewport={"width": 1470, "height": 1040})
        self.addCleanup(self.page.close)
        self.page.set_default_timeout(45000)
        self.page.route("**/*", self.intercept)
        self.errors = []
        self.page.on("pageerror", lambda e: self.errors.append(e))
        self.writes = []
        self.hold = {}
        self.fail_once = set()
        self.data = {
            "/auth/me": {"username": "admin"},
            "/users": [{"id": i, "username": name, "enabled": True}
                       for i, name in [(1, "alpha"), (2, "bravo")]],
            "/nodes": [NODE],
            "/users/1/nodes": [NODE],
            "/users/2/nodes": [NODE],
            "/users/1/remote-nodes": {"mirror_ids": [1]},
            "/cluster/mirrored-nodes": [{"id": 1, "name": "remote", "enabled": True}],
            "/users/1/subscription": {"url": ORIGIN + "/sample-A"},
            "/users/2/subscription": {"url": ORIGIN + "/sample-B"},
            "/config/groups": [{"name": "G1", "type": "select", "proxies": ["DIRECT"]}],
            "/config/rules": [ADVANCED, "MATCH,DIRECT"],
            "/config/server-routing": {"rules": ["MATCH,DIRECT"], "warpGlobal": True},
            "/config": {"config": "mode: rule"},
            "/config/visual": {"proxies": []},
            "/config/generate": {"config": "mode: rule"},
            "/config/sync-status": {"pending": True, "error": "pending changes"},
            "/system/update-info": {
                "current_version": "v1.0.0", "current_channel": "stable", "target_channel": "stable",
                "latest_version": "v1.0.1", "latest_stable": "v1.0.1", "latest_pre": "pre",
                "update_available": True,
            },
        }
        self.disk = "mode: global"

    def tearDown(self):
        self.assertEqual(self.errors, [])

    def intercept(self, route):
        req = route.request
        url = urlparse(req.url)
        if not req.url.startswith(ORIGIN + "/"):
            return route.abort()
        if not url.path.startswith("/api/v1/"):
            path = (DIST / url.path.lstrip("/")).resolve()
            return route.fulfill(path=path if path.is_file() and DIST in path.parents else DIST / "index.html")
        path = url.path[7:]
        query = parse_qs(url.query)
        value = self.data.get(path, [])
        if req.method != "GET":
            if path == "/system/backup/restore-db":
                self.writes.append((path, None))
                self.data["/system/backup/restore-status"] = {"status": "succeeded", "restore_id": "task2"}
                return route.fulfill(status=202, json={"status": "queued", "restore_id": "task2"})
            payload = req.post_data_json if req.post_data else None
            self.writes.append((path, payload))
            if path == "/config/apply":
                self.disk = payload["config"]
            elif path == "/config/rollback":
                self.disk = "mode: global"
            elif path == "/config/sync-retry":
                value = self.data["/config/sync-status"] = {"pending": False}
            elif req.method == "PATCH":
                value.update(payload)
            elif req.method == "PUT":
                value = self.data[path] = payload
        elif path == "/nodes/3/uri":
            value = {"uris": ["link-" + query.get("user_id", ["all"])[0]]}
        elif path == "/config" and query.get("source") == ["active"]:
            value = {"config": self.disk}
        if path in self.hold:
            self.hold[path] = route
            return
        key = (req.method, path)
        if key in self.fail_once:
            self.fail_once.remove(key)
            if path == "/config/apply":
                return route.abort("connectionreset")
            return route.fulfill(status=500, json={"error": "temporary failure"})
        route.fulfill(json=value)

    def button(self, name):
        return self.page.get_by_role("button", name=name, exact=True).first

    def confirm(self):
        self.page.locator(".ant-modal:visible .ant-btn-primary").last.click()

    def choose_user(self, name):
        self.page.locator(".ant-card .ant-select").first.click()
        self.page.locator(".ant-select-item-option").filter(has_text=name).first.click()

    def test_shadowrocket_import_matches_the_selected_subscription(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        base = ORIGIN + "/sample-A"
        url = base + "?target=shadowrocket"
        href = "shadowrocket://add/" + quote(url, safe="")
        link = self.page.get_by_role("link", name="Import into Shadowrocket")
        self.page.goto(ORIGIN + "/share?user=1")
        expect(link).to_have_attribute("href", href)
        expect(self.page.locator(f'input[readonly][value="{url}"]')).to_be_visible()

        # Older servers may only return the generic subscription URL.
        self.data["/nodes/one-click"] = {
            "listener": NODE, "user": {"id": 1}, "username": "alpha", "subscription": base, "links": {},
        }
        self.page.goto(ORIGIN + "/listeners")
        self.button("One-click node").click()
        self.button("Create and get link").click()
        modal = self.page.get_by_role("dialog", name="One-click node")
        expect(modal.get_by_role("textbox")).to_have_value(base)
        expect(link).to_have_count(0)
        modal.locator(".ant-select").click()
        self.page.locator(".ant-select-item-option").filter(has_text="Shadowrocket").click()
        expect(modal.get_by_role("textbox")).to_have_value(url)
        expect(link).to_have_attribute("href", href)

    def test_share_ignores_late_rotation_and_uses_selected_account(self):
        path = "/users/1/subscription/rotate"
        self.hold[path] = None
        self.page.goto(ORIGIN + "/share?user=1")
        first = self.page.locator("input[readonly]").first
        expect(first).to_have_value(ORIGIN + "/sample-A")
        with self.page.expect_request("**" + path):
            self.button("Rotate subscription token").click()
        self.choose_user("bravo")
        expect(first).to_have_value(ORIGIN + "/sample-B")
        with self.page.expect_request_finished(lambda r: r.url.endswith(path)):
            self.hold.pop(path).fulfill(json={"url": ORIGIN + "/rotated-A"})
        self.page.get_by_text("Node URIs", exact=True).click()
        self.page.get_by_text("shared", exact=True).click()
        expect(self.page.locator("input[readonly]:visible").first).to_have_value("link-2")
        expect(first).to_have_value(ORIGIN + "/sample-B")

    def test_remote_read_failure_preserves_bindings(self):
        self.fail_once.add(("GET", "/users/1/remote-nodes"))
        self.page.goto(ORIGIN + "/users")
        self.button("Bind").click()
        self.page.get_by_text("Could not load remote bindings.", exact=False).wait_for()
        self.page.locator(".ant-modal .ant-select-selection-item-remove").first.click()
        self.confirm()
        expect(self.page.locator(".ant-modal:visible")).to_have_count(0)
        self.assertEqual(self.writes, [("/users/1/nodes", {"listener_ids": []})])

    def test_retry_only_failed_binding_write(self):
        self.fail_once.add(("POST", "/users/1/remote-nodes"))
        self.page.goto(ORIGIN + "/users")
        self.button("Bind").click()
        remove = self.page.locator(".ant-modal .ant-select-selection-item-remove")
        expect(remove).to_have_count(2)
        remove.first.click()
        remove.last.click()
        self.confirm()
        self.page.get_by_text("temporary failure").wait_for()
        self.confirm()
        expect(self.page.locator(".ant-modal:visible")).to_have_count(0)
        self.assertEqual(self.writes, [("/users/1/nodes", {"listener_ids": []}),
                                       ("/users/1/remote-nodes", {"mirror_ids": []}),
                                       ("/users/1/remote-nodes", {"mirror_ids": []})])

    def test_routing_failure_retry_and_minimal_patch(self):
        path = "/config/server-routing"
        self.fail_once.add(("GET", path))
        self.page.goto(ORIGIN + "/routing?scope=server")
        self.page.get_by_text("temporary failure").wait_for()
        expect(self.button("Save")).to_be_disabled()
        expect(self.button("Generate & apply")).to_be_disabled()
        self.assertEqual(self.writes, [])
        self.button("Refresh").click()
        self.button("Add rule").click()
        self.page.get_by_placeholder("example.com", exact=True).last.fill("example.org")
        self.button("Save").click()
        self.page.locator(".ant-modal-confirm").wait_for()
        self.assertEqual(self.writes, [(path, {"rules": ["DOMAIN-SUFFIX,example.org,DIRECT", "MATCH,DIRECT"]})])

    def test_group_apply_no_replay_on_dropped_response(self):
        self.fail_once.add(("POST", "/config/apply"))
        self.page.goto(ORIGIN + "/routing")
        self.button("Add group").click()
        self.page.locator(".ant-modal input#name").fill("G2")
        self.confirm()
        self.page.locator(".ant-modal-confirm .ant-btn-primary").click()
        # Wait for the error to surface. Retrying would instead close the dialog.
        self.page.get_by_text("Cannot reach the panel API", exact=False).wait_for()
        self.assertEqual([p for p, _ in self.writes], ["/config/groups", "/config/generate", "/config/apply"])
        self.assertEqual([g["name"] for g in self.data["/config/groups"]], ["G1", "G2"])

    def test_delete_last_group_and_apply(self):
        self.page.goto(ORIGIN + "/routing")
        self.page.get_by_role("row").filter(has_text="G1").get_by_role("button").click()
        self.page.locator(".ant-popconfirm .ant-btn-primary").click()
        self.page.locator(".ant-modal-confirm .ant-btn-primary").click()
        expect(self.page.locator(".ant-modal-confirm")).to_have_count(0)
        self.assertEqual(self.writes, [("/config/groups", []), ("/config/generate", None),
                                      ("/config/apply", {"config": "mode: rule"})])
        self.page.reload()
        self.button("Add group").wait_for()
        expect(self.page.get_by_role("row").filter(has_text="G1")).to_have_count(0)

    def test_advanced_rule_edit_and_reload(self):
        self.page.goto(ORIGIN + "/routing")
        advanced = self.page.locator("main textarea").first
        expect(advanced).to_have_value(ADVANCED)
        edited = ADVANCED.replace("DIRECT", "REJECT")
        advanced.fill("")
        advanced.fill(edited[:-1])
        advanced.press_sequentially(edited[-1])
        self.button("Save").click()
        self.page.locator(".ant-modal-confirm").wait_for()
        self.page.reload()
        expect(advanced).to_have_value(edited)

    def test_active_yaml_rollback_preview_and_sync_retry(self):
        self.page.goto(ORIGIN + "/config?tab=yaml")
        self.button("Retry sync").click()
        expect(self.button("Retry sync")).to_have_count(0)
        editor = self.page.locator("textarea:visible").first
        expect(editor).to_have_value("mode: rule")
        editor.fill("mode: direct")
        self.button("Apply").click()
        self.page.get_by_text("Current configuration file on disk").wait_for()
        expect(editor).to_have_value("mode: direct")
        self.button("Rollback").click()
        expect(editor).to_have_value("mode: global")
        self.button("Generate config").click()
        expect(editor).to_have_value("mode: rule")

    def test_estimated_traffic_marker(self):
        self.data["/users/1/node-traffic"] = {"items": [
            {"listener_id": 1, "listener_name": "old", "billed_used": 512, "billed_estimated": True},
            {"listener_id": 2, "listener_name": "new", "billed_used": 512, "billed_estimated": False},
        ]}
        self.page.goto(ORIGIN + "/users")
        self.button("Node traffic").click()
        modal = self.page.locator(".ant-modal")
        expect(modal.get_by_role("row").filter(has_text="old")).to_contain_text("≈")
        expect(modal.get_by_role("row").filter(has_text="new")).not_to_contain_text("≈")
        modal.get_by_text("includes an estimate for historical traffic.", exact=False).wait_for()

    def test_restore_queued_then_confirmed_after_restart(self):
        status = "/system/backup/restore-status"
        self.data[status] = {"status": "failed", "restore_id": "task1", "error": "staged file missing"}
        self.page.goto(ORIGIN + "/settings?section=security")
        self.page.get_by_text("staged file missing", exact=False).wait_for()
        self.page.locator('input[type="file"][accept=".zip,.db"]').set_input_files({
            "name": "sample.db", "mimeType": "application/octet-stream", "buffer": b"fixture",
        })
        self.confirm()
        self.page.locator(".ant-modal-confirm-warning").get_by_text("Backup validated", exact=False).wait_for()
        self.page.get_by_text("Last restore completed successfully.").wait_for()
        self.page.get_by_text("task2", exact=True).wait_for()

    def test_switch_channel_is_a_separate_action(self):
        self.data["/system/update-info"].update({"update_available": False, "current_version": "v1.0.1"})
        self.page.goto(ORIGIN + "/settings?section=ops")
        self.page.get_by_role("button", name="Switch to pre-release channel").click()
        expect(self.button("Update now")).to_be_disabled()
        with self.page.expect_request("**/system/update"):
            self.confirm()
        self.assertEqual(self.writes[-1], ("/system/update", {"channel": "pre"}))

    def test_ordinary_update_preserves_channel(self):
        self.page.goto(ORIGIN + "/settings?section=ops")
        self.button("Update now").click()
        with self.page.expect_request("**/system/update"):
            self.confirm()
        self.assertEqual(self.writes[-1], ("/system/update", {"channel": "stable"}))


if __name__ == "__main__":
    unittest.main(verbosity=2)
