import 'package:flutter/material.dart';
import 'package:google_fonts/google_fonts.dart';

/// Studio dark tokens from the design doc.
class Studio {
  static const ground = Color(0xFF0E0F12);
  static const card = Color(0xFF1A1C21);
  static const raised = Color(0xFF24272D);
  static const line = Color(0xFF2C2F36);
  static const dock = Color(0xFF1F2126);

  static const cream = Color(0xFFF2F0EA); // the only action colour; main text
  static const ink = Color(0xFF15171C); // text on cream and pastels
  static const text2 = Color(0xFFD2D0D8);
  static const muted = Color(0xFF9C9AA3);
  static const dim = Color(0xFF6F6D75);

  static const lavender = Color(0xFFC3C5FA); // weekly
  static const lavenderDeep = Color(0xFF3E41B0);
  static const coral = Color(0xFFFFC2AC); // make-up, warnings
  static const coralDeep = Color(0xFFB8401D);
  static const coralText = Color(0xFFFFB59C);
  static const coralTint = Color(0xFF3A2621);
  static const mint = Color(0xFFC4E6CE); // demos, positive
  static const mintDeep = Color(0xFF276A43);
  static const mintTint = Color(0xFF1D2A22);

  static const radius = 16.0;
  static const radiusLarge = 24.0;

  /// Bricolage Grotesque for headings and big numbers, falling back to DM Sans.
  static TextStyle display(double size, {FontWeight weight = FontWeight.w700, Color color = cream}) {
    final base = TextStyle(fontSize: size, fontWeight: weight, color: color, height: 1.1, letterSpacing: -0.5);
    try {
      return GoogleFonts.getFont('Bricolage Grotesque', textStyle: base);
    } catch (_) {
      return GoogleFonts.dmSans(textStyle: base);
    }
  }

  static ThemeData theme() {
    final scheme = const ColorScheme.dark(
      primary: cream,
      onPrimary: ink,
      secondary: lavender,
      onSecondary: ink,
      tertiary: mint,
      error: coralText,
      onError: ink,
      surface: card,
      onSurface: cream,
    );
    final text = GoogleFonts.dmSansTextTheme(ThemeData.dark().textTheme).apply(bodyColor: cream, displayColor: cream);
    final pill = RoundedRectangleBorder(borderRadius: BorderRadius.circular(999));
    return ThemeData(
      useMaterial3: true,
      brightness: Brightness.dark,
      colorScheme: scheme,
      scaffoldBackgroundColor: ground,
      textTheme: text.copyWith(
        headlineLarge: display(32),
        headlineMedium: display(26),
        headlineSmall: display(22),
        titleLarge: display(20, weight: FontWeight.w600),
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: ground,
        foregroundColor: cream,
        elevation: 0,
        scrolledUnderElevation: 0,
        titleTextStyle: display(20, weight: FontWeight.w600),
      ),
      cardTheme: CardThemeData(
        color: card,
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(radius)),
      ),
      dividerTheme: const DividerThemeData(color: line, thickness: 1, space: 1),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: cream,
          foregroundColor: ink,
          disabledBackgroundColor: raised,
          disabledForegroundColor: dim,
          minimumSize: const Size.fromHeight(52),
          shape: pill,
          textStyle: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16),
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: cream,
          side: const BorderSide(color: line),
          minimumSize: const Size.fromHeight(48),
          shape: pill,
        ),
      ),
      textButtonTheme: TextButtonThemeData(style: TextButton.styleFrom(foregroundColor: cream)),
      chipTheme: ChipThemeData(
        backgroundColor: raised,
        selectedColor: cream,
        labelStyle: const TextStyle(color: cream),
        secondaryLabelStyle: const TextStyle(color: ink),
        side: BorderSide.none,
        shape: pill,
        showCheckmark: false,
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: raised,
        hintStyle: const TextStyle(color: dim),
        labelStyle: const TextStyle(color: muted),
        border: OutlineInputBorder(borderRadius: BorderRadius.circular(radius), borderSide: BorderSide.none),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(radius),
          borderSide: const BorderSide(color: cream),
        ),
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      ),
      bottomSheetTheme: const BottomSheetThemeData(
        backgroundColor: card,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(radiusLarge))),
      ),
      snackBarTheme: const SnackBarThemeData(
        backgroundColor: cream,
        contentTextStyle: TextStyle(color: ink),
        behavior: SnackBarBehavior.floating,
      ),
      checkboxTheme: CheckboxThemeData(
        fillColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? cream : Colors.transparent),
        checkColor: WidgetStateProperty.all(ink),
        side: const BorderSide(color: muted, width: 1.5),
      ),
      switchTheme: SwitchThemeData(
        thumbColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? ink : muted),
        trackColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? cream : raised),
      ),
    );
  }
}

/// Colour of each kind of class.
Color kindColor(String kind) {
  switch (kind) {
    case 'weekly':
      return Studio.lavender;
    case 'makeup':
      return Studio.coral;
    case 'demo':
      return Studio.mint;
    case 'extra':
      return Studio.coral;
  }
  return Studio.raised;
}

String kindLabel(String kind) {
  switch (kind) {
    case 'weekly':
      return 'Weekly';
    case 'makeup':
      return 'Make-up';
    case 'demo':
      return 'Demo';
    case 'extra':
      return 'Paid extra';
  }
  return kind;
}
