// Every colour, size and font in the app comes from here. These greys are the
// wireframe palette; changing them recolours all three accounts.
export const color = {
  page: '#f7f7f7',
  surface: '#ffffff',
  tint: '#ececec',
  line: '#dedede',
  ink: '#1f1f1f',
  muted: '#636363',
  primary: '#2b2b2b',
  onPrimary: '#ffffff',
  shade: 'rgba(0, 0, 0, 0.4)',
};

export const radius = { control: 10, card: 16 };

const regular = 'Figtree_400Regular';
const strong = 'Figtree_600SemiBold';

export const type = {
  title: { fontFamily: strong, fontSize: 26, lineHeight: 32, letterSpacing: -0.4 },
  heading: { fontFamily: strong, fontSize: 18, lineHeight: 24 },
  body: { fontFamily: regular, fontSize: 16, lineHeight: 24 },
  strong: { fontFamily: strong, fontSize: 16, lineHeight: 24 },
  small: { fontFamily: regular, fontSize: 14, lineHeight: 20 },
  smallStrong: { fontFamily: strong, fontSize: 14, lineHeight: 20 },
} as const;
