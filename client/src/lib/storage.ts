import * as SecureStore from 'expo-secure-store';

// Phones keep the sign-in in the system keychain.
export const load = (key: string) => SecureStore.getItemAsync(key);
export const save = (key: string, value: string | null) =>
  value === null ? SecureStore.deleteItemAsync(key) : SecureStore.setItemAsync(key, value);
