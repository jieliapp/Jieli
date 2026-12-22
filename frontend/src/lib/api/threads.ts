import { api } from './client';
import type {
  ThreadDetail,
  ThreadFacets,
  ThreadListFilters,
  ThreadListResult,
  ThreadSummary,
  ThreadMessage,
  TranscriptPage,
  Visibility
} from './types';

export interface ThreadMetaUpdate {
  title?: string;
  visibility?: Visibility;
  labels?: string[];
}

export const threadsApi = {
  list: (filters: ThreadListFilters = {}, signal?: AbortSignal) =>
    api.get<ThreadListResult>(
      '/threads',
      {
        search: filters.search,
        provider: filters.provider,
        repo: filters.repo,
        label: filters.label,
        visibility: filters.visibility,
        archived: filters.archived,
        sort: filters.sort,
        page: filters.page,
        page_size: filters.page_size
      },
      signal
    ),

  recent: (limit = 9) =>
    api.get<ThreadListResult>('/threads', {
      page_size: limit,
      page: 1,
      sort: 'updated',
      archived: false
    }),

  facets: () => api.get<ThreadFacets>('/threads/facets'),

  detail: (id: number | string, signal?: AbortSignal) => api.get<ThreadDetail>(`/threads/${id}`, undefined, signal),

  shared: (slug: string) => api.get<ThreadDetail>(`/share/${slug}`),

  page: (resource: string, after?: number, revision?: string, signal?: AbortSignal) =>
    api.get<TranscriptPage>(`${resource}/messages`, { after, revision }, signal),

  window: (resource: string, cursor: {after: number} | {before: number | 'end'} | {from: number}, revision: string, signal: AbortSignal) =>
    api.get<TranscriptPage>(`${resource}/messages`, { ...cursor, revision }, signal),

  prompts: (resource: string, revision: string, signal: AbortSignal) =>
    api.get<{position: number; preview: string; bookmarked?: boolean}[]>(`${resource}/messages/prompts`, { revision }, signal),

  bookmark: (resource: string, revision: string, position: number, bookmarked: boolean) =>
    api.put<boolean>(`${resource}/bookmark`, { revision, position, bookmarked }),

  message: (resource: string, position: number, revision: string, signal?: AbortSignal) =>
    api.get<ThreadMessage>(`${resource}/messages/${position}`, { revision }, signal),

  updateMeta: (id: number | string, meta: ThreadMetaUpdate) =>
    api.patch<ThreadSummary>(`/threads/${id}/meta`, meta),

  archive: (id: number | string, archived: boolean) =>
    api.post<ThreadSummary>(`/threads/${id}/archive`, { archived }),

  remove: (id: number | string) => api.delete<void>(`/threads/${id}`)
};
