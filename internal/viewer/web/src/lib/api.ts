import type { EventDetailResponse, EventsResponse, ProxyPassRelatedResponse, SessionResponse, TrafficSnapshot } from "@/types/capture";

async function requestJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, {
    headers: { Accept: "application/json" },
    signal,
  });
  const payload = await response.json();
  if (!response.ok) {
    throw new Error(payload?.error || `Request failed with status ${response.status}`);
  }
  return payload as T;
}

export function fetchSession(signal?: AbortSignal): Promise<SessionResponse> {
  return requestJSON<SessionResponse>("api/session", signal);
}

export function fetchEvents(query: string, signal?: AbortSignal): Promise<EventsResponse> {
  return requestJSON<EventsResponse>(`api/events?${query}`, signal);
}

export function fetchTraffic(query: string, signal: AbortSignal): Promise<TrafficSnapshot> {
  return requestJSON<TrafficSnapshot>(`api/traffic?${query}`, signal);
}

export function fetchEventDetail(sequence: number, signal?: AbortSignal): Promise<EventDetailResponse> {
  return requestJSON<EventDetailResponse>(`api/events/${sequence}`, signal);
}

export function fetchProxyPassRelated(sequence: number, offset: number, signal: AbortSignal): Promise<ProxyPassRelatedResponse> {
  const query = new URLSearchParams({ sequence: String(sequence), offset: String(offset), limit: "50" });
  return requestJSON<ProxyPassRelatedResponse>(`api/proxypass-related?${query}`, signal);
}

export async function validateDisplayFilter(expression: string, signal?: AbortSignal): Promise<string> {
  const query = new URLSearchParams({ display_filter: expression });
  const result = await requestJSON<{ error: string }>(`api/validate-filter?${query}`, signal);
  return result.error;
}
