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

/** Every gap and padding. `section` goes above a labelled group, `s` between a label and what it names. */
export const space = { xs: 4, s: 8, m: 12, l: 16, card: 20, xl: 24, section: 32 };

/** The least height of anything you tap. Always a minHeight, so larger text can grow it. */
export const control = 48;

const regular = 'Figtree_400Regular';
const strong = 'Figtree_600SemiBold';

export const type = {
  display: { fontFamily: strong, fontSize: 40, lineHeight: 48, letterSpacing: -0.8 },
  title: { fontFamily: strong, fontSize: 24, lineHeight: 32, letterSpacing: -0.4 },
  heading: { fontFamily: strong, fontSize: 20, lineHeight: 28, letterSpacing: -0.2 },
  body: { fontFamily: regular, fontSize: 16, lineHeight: 24 },
  strong: { fontFamily: strong, fontSize: 16, lineHeight: 24 },
  small: { fontFamily: regular, fontSize: 14, lineHeight: 20 },
  smallStrong: { fontFamily: strong, fontSize: 14, lineHeight: 20 },
  caption: { fontFamily: regular, fontSize: 12, lineHeight: 16 },
} as const;
