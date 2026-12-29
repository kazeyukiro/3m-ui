package user

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestCredentialRetryAfterTransientFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := NewService(nil)
		defer svc.SetCredentialsChangedHandler(nil)
		var calls atomic.Int32
		svc.SetCredentialsChangedHandler(func() error {
			if calls.Add(1) < 3 {
				return errors.New("transient")
			}
			return nil
		})
		svc.notifyCredentialsChanged()
		svc.notifyCredentialsChanged()
		time.Sleep(credentialDebounce)
		synctest.Wait()
		if st := svc.CredentialsSyncStatus(); !st.Pending || st.Error == "" || calls.Load() != 1 {
			t.Fatal(st, calls.Load())
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatal(calls.Load())
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatal("retry did not back off")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if st := svc.CredentialsSyncStatus(); st.Pending || st.Error != "" || calls.Load() != 3 {
			t.Fatal(st, calls.Load())
		}
		svc.RetryCredentialsSync()
		time.Sleep(time.Minute)
		if calls.Load() != 3 {
			t.Fatal("clean revision reapplied")
		}
	})
}

func TestCredentialChangeDuringApplyAndManualRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := NewService(nil)
		defer svc.SetCredentialsChangedHandler(nil)
		release := make(chan struct{})
		var calls atomic.Int32
		svc.SetCredentialsChangedHandler(func() error {
			switch calls.Add(1) {
			case 1:
				<-release
			case 2:
				return errors.New("transient")
			}
			return nil
		})
		svc.notifyCredentialsChanged()
		time.Sleep(time.Second)
		svc.notifyCredentialsChanged()
		time.Sleep(time.Second)
		if calls.Load() != 1 {
			t.Fatal("overlapping sync")
		}
		close(release)
		synctest.Wait()
		if !svc.CredentialsSyncStatus().Pending {
			t.Fatal("old completion acknowledged a new edit")
		}
		time.Sleep(credentialDebounce)
		synctest.Wait()
		if calls.Load() != 2 || svc.CredentialsSyncStatus().Error == "" {
			t.Fatal("second revision missing")
		}
		svc.RetryCredentialsSync()
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if calls.Load() != 3 || svc.CredentialsSyncStatus().Pending {
			t.Fatal("manual retry failed")
		}
		time.Sleep(time.Minute)
		if calls.Load() != 3 {
			t.Fatal("obsolete timer reapplied configuration")
		}
	})
}
