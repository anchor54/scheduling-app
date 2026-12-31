export const load = async (key: string) => { try { return localStorage.getItem(key); } catch { return null; } };
export const save = async (key: string, value: string | null) => {
  try { if (value === null) localStorage.removeItem(key); else localStorage.setItem(key, value); } catch { /* private window */ }
};
