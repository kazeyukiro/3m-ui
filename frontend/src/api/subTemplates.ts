import client from './client';

export interface SubTemplateStats {
  removed_proxies: number;
  removed_providers: number;
  node_groups: number;
  groups: number;
  rules: number;
}

export interface SubTemplateItem {
  id: string;
  name: string;
  content: string;
  builtin: boolean;
  source_url?: string;
  auto_hours?: number;
  updated_at: string;
  last_fetch?: string;
  last_error?: string;
}

export interface SubTemplateListResponse {
  active_id: string;
  templates: SubTemplateItem[];
}

export interface SubTemplateSaveResponse {
  template: SubTemplateItem;
  stats: SubTemplateStats;
  warnings?: string[];
}

export interface SubTemplateInput {
  name: string;
  content?: string;
  source_url?: string;
  auto_hours?: number;
}

export const fetchSubTemplates = () =>
  client.get<SubTemplateListResponse>('/sub-templates').then((r) => r.data);

export const setActiveSubTemplate = (id: string) =>
  client.post('/sub-templates/active', { id }).then((r) => r.data);

export const createSubTemplate = (body: SubTemplateInput) =>
  client.post<SubTemplateSaveResponse>('/sub-templates', body).then((r) => r.data);

export const updateSubTemplate = (id: string, body: SubTemplateInput) =>
  client.put<SubTemplateSaveResponse>(`/sub-templates/${encodeURIComponent(id)}`, body).then((r) => r.data);

export const deleteSubTemplate = (id: string) =>
  client.delete(`/sub-templates/${encodeURIComponent(id)}`).then((r) => r.data);

export const fetchSubTemplateURL = (url: string) =>
  client.post<{ content: string; stats: SubTemplateStats; warnings?: string[] }>('/sub-templates/fetch-url', { url }).then((r) => r.data);

export const refreshLinkedSubTemplate = (id: string) =>
  client.post<SubTemplateSaveResponse>(`/sub-templates/${encodeURIComponent(id)}/fetch`).then((r) => r.data);
