import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../api/client.dart';
import '../api/models.dart';
import '../theme.dart';

// --- formatting ---

String fmtTime(DateTime t) => DateFormat('h:mm a').format(t);
String fmtDay(DateTime t) => DateFormat('EEE d MMM').format(t);
String fmtDayTime(DateTime t) => '${fmtDay(t)} · ${fmtTime(t)}';
String fmtYmd(DateTime t) => DateFormat('yyyy-MM-dd').format(t);
bool sameDay(DateTime a, DateTime b) => a.year == b.year && a.month == b.month && a.day == b.day;

String relativeDay(DateTime t) {
  final now = DateTime.now();
  if (sameDay(t, now)) return 'Today';
  if (sameDay(t, now.add(const Duration(days: 1)))) return 'Tomorrow';
  return fmtDay(t);
}

// --- actions ---

/// Runs an API call, shows its error as a snackbar, and returns whether it worked.
Future<bool> runAction(BuildContext context, Future<void> Function() action, {String? success}) async {
  final messenger = ScaffoldMessenger.of(context);
  try {
    await action();
    if (success != null) messenger.showSnackBar(SnackBar(content: Text(success)));
    return true;
  } on ApiException catch (e) {
    messenger.showSnackBar(SnackBar(content: Text(e.message)));
  } catch (e) {
    messenger.showSnackBar(SnackBar(content: Text('$e')));
  }
  return false;
}

Future<bool> confirm(BuildContext context, String title, String body, {String ok = 'Confirm'}) async {
  final res = await showModalBottomSheet<bool>(
    context: context,
    builder: (c) => SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(24, 24, 24, 16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(title, style: Studio.display(22)),
            const SizedBox(height: 8),
            Text(body, style: const TextStyle(color: Studio.text2)),
            const SizedBox(height: 24),
            FilledButton(onPressed: () => Navigator.pop(c, true), child: Text(ok)),
            const SizedBox(height: 8),
            OutlinedButton(onPressed: () => Navigator.pop(c, false), child: const Text('Not now')),
          ],
        ),
      ),
    ),
  );
  return res ?? false;
}

// --- loading ---

/// Loads data with a spinner, an error with Retry, and pull-to-refresh.
class Loader<T> extends StatefulWidget {
  const Loader({super.key, required this.load, required this.builder});

  final Future<T> Function() load;
  final Widget Function(BuildContext context, T data, Future<void> Function() reload) builder;

  @override
  State<Loader<T>> createState() => _LoaderState<T>();
}

class _LoaderState<T> extends State<Loader<T>> {
  T? _data;
  Object? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _reload();
  }

  Future<void> _reload() async {
    setState(() => _loading = _data == null);
    try {
      final d = await widget.load();
      if (!mounted) return;
      setState(() {
        _data = d;
        _error = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading && _data == null) {
      return const Center(child: CircularProgressIndicator(color: Studio.cream));
    }
    if (_error != null && _data == null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Text('$_error', textAlign: TextAlign.center, style: const TextStyle(color: Studio.text2)),
            const SizedBox(height: 16),
            OutlinedButton(onPressed: _reload, child: const Text('Retry')),
          ]),
        ),
      );
    }
    return RefreshIndicator(
      color: Studio.ink,
      backgroundColor: Studio.cream,
      onRefresh: _reload,
      child: widget.builder(context, _data as T, _reload),
    );
  }
}

/// A scrollable page body with the standard padding (works with pull-to-refresh).
class PageList extends StatelessWidget {
  const PageList({super.key, required this.children, this.bottomPadding = 120});
  final List<Widget> children;
  final double bottomPadding;

  @override
  Widget build(BuildContext context) => ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: EdgeInsets.fromLTRB(20, 8, 20, bottomPadding),
        children: children,
      );
}

// --- pieces ---

class SectionTitle extends StatelessWidget {
  const SectionTitle(this.text, {super.key, this.trailing});
  final String text;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(top: 24, bottom: 12),
        child: Row(children: [
          Expanded(child: Text(text, style: Studio.display(18, weight: FontWeight.w600))),
          if (trailing != null) trailing!,
        ]),
      );
}

class Tag extends StatelessWidget {
  const Tag(this.text, {super.key, this.color = Studio.raised, this.textColor});
  final String text;
  final Color color;
  final Color? textColor;

  factory Tag.status(String status) {
    switch (status) {
      case 'pending':
      case 'submitted':
        return Tag('Pending', color: Studio.coralTint, textColor: Studio.coralText);
      case 'action_needed':
        return Tag('Action needed', color: Studio.coralTint, textColor: Studio.coralText);
      case 'confirmed':
      case 'approved':
      case 'accepted':
        return Tag('Approved', color: Studio.mintTint, textColor: Studio.mint);
      case 'attended':
        return Tag('Done', color: Studio.mintTint, textColor: Studio.mint);
      case 'missed':
        return Tag('Missed', color: Studio.coral, textColor: Studio.ink);
      case 'cancelled':
        return const Tag('Cancelled', textColor: Studio.muted);
      case 'declined':
        return const Tag('Declined', textColor: Studio.muted);
      case 'suggested':
        return Tag('New time suggested', color: Studio.lavender, textColor: Studio.ink);
    }
    return Tag(status);
  }

  factory Tag.kind(String kind) => Tag(kindLabel(kind), color: kindColor(kind), textColor: Studio.ink);

  @override
  Widget build(BuildContext context) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(999)),
        child: Text(text, style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: textColor ?? Studio.cream)),
      );
}

/// "7 / 8 used" over segmented bars — shown wherever a booking spends a class.
class BudgetMeter extends StatelessWidget {
  const BudgetMeter({super.key, required this.used, required this.total, this.adding = 0});
  final int used, total, adding;

  @override
  Widget build(BuildContext context) {
    final over = used + adding > total;
    return Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(color: Studio.card, borderRadius: BorderRadius.circular(Studio.radiusLarge)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const Text('Classes this month', style: TextStyle(color: Studio.muted)),
        const SizedBox(height: 6),
        Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
          Text('${used + adding}', style: Studio.display(48, weight: FontWeight.w800, color: over ? Studio.coralText : Studio.cream)),
          Padding(
            padding: const EdgeInsets.only(bottom: 6, left: 4),
            child: Text(' / $total used', style: Studio.display(20, weight: FontWeight.w600, color: Studio.muted)),
          ),
        ]),
        const SizedBox(height: 14),
        Row(
          children: List.generate(total == 0 ? 1 : total, (i) {
            final Color c;
            if (total == 0) {
              c = Studio.raised;
            } else if (i < used) {
              c = Studio.lavender;
            } else if (i < used + adding) {
              c = Studio.cream;
            } else {
              c = Studio.raised;
            }
            return Expanded(
              child: Container(
                height: 8,
                margin: EdgeInsets.only(right: i == total - 1 ? 0 : 4),
                decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(4)),
              ),
            );
          }),
        ),
        if (over) ...[
          const SizedBox(height: 10),
          const Text('Over your monthly classes — extra classes are paid.', style: TextStyle(color: Studio.coralText)),
        ],
      ]),
    );
  }
}

/// A class as a pastel card, coloured by its kind.
class ClassCard extends StatelessWidget {
  const ClassCard({super.key, required this.booking, this.onTap, this.showStudent = false, this.big = false});
  final Booking booking;
  final VoidCallback? onTap;
  final bool showStudent, big;

  @override
  Widget build(BuildContext context) {
    final b = booking;
    final faded = b.status == 'cancelled' || b.status == 'declined';
    final bg = faded ? Studio.card : kindColor(b.kind);
    final fg = faded ? Studio.muted : Studio.ink;
    return Material(
      color: bg,
      borderRadius: BorderRadius.circular(Studio.radiusLarge),
      child: InkWell(
        borderRadius: BorderRadius.circular(Studio.radiusLarge),
        onTap: onTap,
        child: Padding(
          padding: EdgeInsets.all(big ? 22 : 16),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            // Big-numeral date block.
            Column(children: [
              Text('${b.startsAt.day}', style: Studio.display(big ? 40 : 30, weight: FontWeight.w800, color: fg)),
              Text(DateFormat('MMM').format(b.startsAt).toUpperCase(),
                  style: TextStyle(color: fg, fontSize: 11, fontWeight: FontWeight.w700, letterSpacing: 1)),
            ]),
            const SizedBox(width: 16),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text('${DateFormat('EEEE').format(b.startsAt)} · ${fmtTime(b.startsAt)}',
                    style: TextStyle(color: fg, fontWeight: FontWeight.w700, fontSize: big ? 18 : 15)),
                const SizedBox(height: 4),
                Text(showStudent ? b.studentName : 'with ${b.teacherName}',
                    style: TextStyle(color: fg.withAlpha(200))),
                Text('${b.minutes} min', style: TextStyle(color: fg.withAlpha(160), fontSize: 12)),
              ]),
            ),
            Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
              Text(kindLabel(b.kind), style: TextStyle(color: fg, fontWeight: FontWeight.w600, fontSize: 12)),
              const SizedBox(height: 6),
              if (b.status != 'confirmed') Tag.status(b.status),
            ]),
          ]),
        ),
      ),
    );
  }
}

class Panel extends StatelessWidget {
  const Panel({super.key, required this.child, this.padding = const EdgeInsets.all(16), this.color = Studio.card, this.onTap});
  final Widget child;
  final EdgeInsets padding;
  final Color color;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => Material(
        color: color,
        borderRadius: BorderRadius.circular(Studio.radius),
        child: InkWell(
          borderRadius: BorderRadius.circular(Studio.radius),
          onTap: onTap,
          child: Padding(padding: padding, child: child),
        ),
      );
}

class Empty extends StatelessWidget {
  const Empty(this.text, {super.key});
  final String text;

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 24),
        child: Text(text, textAlign: TextAlign.center, style: const TextStyle(color: Studio.muted)),
      );
}

class Gap extends StatelessWidget {
  const Gap([this.size = 12, Key? key]) : super(key: key);
  final double size;
  @override
  Widget build(BuildContext context) => SizedBox(height: size, width: size);
}

/// Notice strip in coral (attention) or mint (positive).
class Callout extends StatelessWidget {
  const Callout(this.text, {super.key, this.positive = false, this.action});
  final String text;
  final bool positive;
  final Widget? action;

  @override
  Widget build(BuildContext context) => Container(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: positive ? Studio.mintTint : Studio.coralTint,
          borderRadius: BorderRadius.circular(Studio.radius),
        ),
        child: Row(children: [
          Expanded(child: Text(text, style: TextStyle(color: positive ? Studio.mint : Studio.coralText))),
          if (action != null) action!,
        ]),
      );
}

// --- navigation dock ---

class DockItem {
  const DockItem(this.icon, this.label);
  final IconData icon;
  final String label;
}

/// Floating dock: the active tab is a labelled cream pill, the others are icons.
class Dock extends StatelessWidget {
  const Dock({super.key, required this.items, required this.index, required this.onTap});
  final List<DockItem> items;
  final int index;
  final ValueChanged<int> onTap;

  @override
  Widget build(BuildContext context) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 12),
          child: Container(
            height: 64,
            padding: const EdgeInsets.all(8),
            decoration: BoxDecoration(color: Studio.dock, borderRadius: BorderRadius.circular(999)),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                for (var i = 0; i < items.length; i++)
                  GestureDetector(
                    onTap: () => onTap(i),
                    behavior: HitTestBehavior.opaque,
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 180),
                      padding: EdgeInsets.symmetric(horizontal: i == index ? 18 : 14),
                      height: 48,
                      decoration: BoxDecoration(
                        color: i == index ? Studio.cream : Colors.transparent,
                        borderRadius: BorderRadius.circular(999),
                      ),
                      child: Row(children: [
                        Icon(items[i].icon, color: i == index ? Studio.ink : Studio.muted, semanticLabel: items[i].label),
                        if (i == index) ...[
                          const SizedBox(width: 8),
                          Text(items[i].label, style: const TextStyle(color: Studio.ink, fontWeight: FontWeight.w700)),
                        ],
                      ]),
                    ),
                  ),
              ],
            ),
          ),
        ),
      );
}

/// A shell with a floating dock over the page.
class DockShell extends StatefulWidget {
  const DockShell({super.key, required this.items, required this.pages});
  final List<DockItem> items;
  final List<Widget> pages;

  @override
  State<DockShell> createState() => _DockShellState();
}

class _DockShellState extends State<DockShell> {
  int _index = 0;

  @override
  Widget build(BuildContext context) => Scaffold(
        extendBody: true,
        body: IndexedStack(index: _index, children: widget.pages),
        bottomNavigationBar: Dock(items: widget.items, index: _index, onTap: (i) => setState(() => _index = i)),
      );
}

// --- slot picking ---

/// Pick a day, then a time, from open slots (N-Availability, F3 pickers, S-Reschedule).
class SlotPicker extends StatefulWidget {
  const SlotPicker({super.key, required this.slots, required this.onChanged, this.selected});
  final List<Slot> slots;
  final Slot? selected;
  final ValueChanged<Slot?> onChanged;

  @override
  State<SlotPicker> createState() => _SlotPickerState();
}

class _SlotPickerState extends State<SlotPicker> {
  DateTime? _day;

  List<DateTime> get _days {
    final out = <DateTime>[];
    for (final s in widget.slots) {
      final d = DateTime(s.startsAt.year, s.startsAt.month, s.startsAt.day);
      if (!out.contains(d)) out.add(d);
    }
    return out;
  }

  @override
  Widget build(BuildContext context) {
    final days = _days;
    if (days.isEmpty) return const Empty('No open times in the next four weeks.');
    final day = _day ?? (widget.selected != null ? DateTime(widget.selected!.startsAt.year, widget.selected!.startsAt.month, widget.selected!.startsAt.day) : days.first);
    final times = widget.slots.where((s) => sameDay(s.startsAt, day)).toList();
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      SizedBox(
        height: 84,
        child: ListView.separated(
          scrollDirection: Axis.horizontal,
          itemCount: days.length,
          separatorBuilder: (_, __) => const SizedBox(width: 8),
          itemBuilder: (_, i) {
            final d = days[i];
            final on = sameDay(d, day);
            return GestureDetector(
              onTap: () {
                setState(() => _day = d);
                widget.onChanged(null);
              },
              child: Container(
                width: 64,
                decoration: BoxDecoration(color: on ? Studio.cream : Studio.raised, borderRadius: BorderRadius.circular(Studio.radius)),
                child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
                  Text(DateFormat('EEE').format(d), style: TextStyle(color: on ? Studio.ink : Studio.muted, fontSize: 12)),
                  Text('${d.day}', style: Studio.display(24, color: on ? Studio.ink : Studio.cream)),
                  Text(DateFormat('MMM').format(d), style: TextStyle(color: on ? Studio.ink : Studio.muted, fontSize: 11)),
                ]),
              ),
            );
          },
        ),
      ),
      const SizedBox(height: 16),
      Wrap(spacing: 8, runSpacing: 8, children: [
        for (final s in times)
          ChoiceChip(
            label: Text('${fmtTime(s.startsAt)}${s.seatsLeft == 1 ? ' · 1 seat' : ''}'),
            selected: widget.selected?.id == s.id,
            labelStyle: TextStyle(color: widget.selected?.id == s.id ? Studio.ink : Studio.cream, fontWeight: FontWeight.w600),
            onSelected: (_) => widget.onChanged(s),
          ),
      ]),
    ]);
  }
}
