import { api } from './client';
import type {
  MemoryDetail,
  MemoryFacets,
  MemoryListFilters,
  MemoryListResult
} from './types';

export const memoriesApi = {
  list: (filters: MemoryListFilters = {}, signal?: AbortSignal) =>
    api.get<MemoryListResult>(
      '/memories',
      {
        search: filters.search,
        repo: filters.repo,
        provider: filters.provider,
        kind: filters.kind,
        include_index: filters.include_index,
        page: filters.page,
        page_size: filters.page_size
      },
      signal
    ),

  facets: () => api.get<MemoryFacets>('/memories/facets'),

  detail: (id: number | string, repo?: string, signal?: AbortSignal) =>
    api.get<MemoryDetail>(`/memories/${encodeURIComponent(String(id))}`, { repo }, signal)
};
