import Constants from 'expo-constants';
import { Platform } from 'react-native';

/**
 * Where the server is. Set EXPO_PUBLIC_API_URL for real builds. While developing,
 * the app finds the server on the same computer that runs Expo, even from a phone.
 */
function baseUrl(): string {
  const set = process.env.EXPO_PUBLIC_API_URL;
  if (set) return set.replace(/\/$/, '');
  if (Platform.OS === 'web') return __DEV__ ? `http://${window.location.hostname}:8080` : window.location.origin;
  const host = Constants.expoConfig?.hostUri?.split(':')[0];
  return `http://${host ?? 'localhost'}:8080`;
}
const BASE = baseUrl();

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) { super(message); }
}

let token: string | null = null;
let onSignedOut = () => {};
export const setToken = (t: string | null) => { token = t; };
export const whenSignedOut = (fn: () => void) => { onSignedOut = fn; };

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${BASE}/api${path}`, {
      method,
      headers: { ...(body === undefined ? {} : { 'Content-Type': 'application/json' }), ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'offline', "We can't reach the school right now. Check your connection and try again.");
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && token) onSignedOut();
    throw new ApiError(res.status, data?.code ?? 'internal', data?.message ?? 'Something went wrong. Please try again.');
  }
  return data as T;
}

export const api = {
  get: <T>(path: string) => request<T>('GET', path),
  post: <T = unknown>(path: string, body: unknown = {}) => request<T>('POST', path, body),
  put: <T = unknown>(path: string, body: unknown) => request<T>('PUT', path, body),
  patch: <T = unknown>(path: string, body: unknown) => request<T>('PATCH', path, body),
  delete: <T = unknown>(path: string) => request<T>('DELETE', path),
};
