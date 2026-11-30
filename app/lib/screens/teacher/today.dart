import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../student/notifications.dart';
import 'calendar.dart';
import 'class_screen.dart';
import 'materials.dart';

/// T-Today: the next class with a countdown, Requests and Open seats tiles, then the day's timeline.
class TodayScreen extends StatelessWidget {
  const TodayScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final session = AppScope.of(context);
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Loader<Map<String, dynamic>>(
          load: () async => await context.api.get('/teacher/today') as Map<String, dynamic>,
          builder: (context, t, reload) {
            final next = t['next_class'] == null ? null : Booking.fromJson(t['next_class'] as Map<String, dynamic>);
            final timeline = (t['timeline'] as List).map((e) => Slot.fromJson(e as Map<String, dynamic>)).toList();
            Future<void> open(Widget page) async {
              await Navigator.push(context, MaterialPageRoute(builder: (_) => page));
              await reload();
            }

            return PageList(children: [
              Row(children: [
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(DateFormat('EEEE d MMMM').format(DateTime.now()), style: const TextStyle(color: Studio.muted)),
                    Text('Hi ${session.me?.user.firstName ?? ''}', style: Studio.display(30)),
                  ]),
                ),
                IconButton(icon: const Icon(Icons.notifications_none), onPressed: () => open(const NotificationsScreen())),
                PopupMenuButton<String>(
                  icon: const Icon(Icons.more_vert),
                  color: Studio.raised,
                  onSelected: (v) {
                    if (v == 'materials') open(const MaterialsScreen());
                    if (v == 'month') open(const MonthSummaryScreen());
                    if (v == 'logout') session.logout();
                  },
                  itemBuilder: (_) => const [
                    PopupMenuItem(value: 'materials', child: Text('Materials')),
                    PopupMenuItem(value: 'month', child: Text('This month')),
                    PopupMenuItem(value: 'logout', child: Text('Sign out')),
                  ],
                ),
              ]),
              const Gap(16),
              if (next != null)
                Panel(
                  color: kindColor(next.kind),
                  padding: const EdgeInsets.all(22),
                  onTap: () => open(ClassScreen(bookingId: next.id)),
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text('Next class · ${_countdown(next.startsAt)}', style: const TextStyle(color: Studio.ink, fontWeight: FontWeight.w600)),
                    const Gap(8),
                    Text(next.studentName, style: Studio.display(28, color: Studio.ink)),
                    Text('${relativeDay(next.startsAt)} · ${fmtTime(next.startsAt)} · ${kindLabel(next.kind)}',
                        style: const TextStyle(color: Studio.ink)),
                  ]),
                )
              else
                const Panel(child: Text('No upcoming classes.', style: TextStyle(color: Studio.muted))),
              const Gap(12),
              Row(children: [
                Expanded(child: _Tile('${t['pending_requests']}', 'Requests', Studio.coral)),
                const Gap(),
                Expanded(child: _Tile('${t['open_seats']}', 'Open seats today', Studio.mint)),
              ]),
              SectionTitle('Today',
                  trailing: TextButton(onPressed: () => open(const CalendarScreen(standalone: true)), child: const Text('My slots'))),
              if (timeline.isEmpty) const Empty('No slots today.'),
              for (final s in timeline) ...[
                _TimelineSlot(slot: s, onTapBooking: (b) => open(ClassScreen(bookingId: b.id))),
                const Gap(8),
              ],
            ]);
          },
        ),
      ),
    );
  }

  static String _countdown(DateTime t) {
    final d = t.difference(DateTime.now());
    if (d.inMinutes < 60) return 'in ${d.inMinutes} min';
    if (d.inHours < 24) return 'in ${d.inHours} h ${d.inMinutes % 60} min';
    return 'in ${d.inDays} days';
  }
}

class _Tile extends StatelessWidget {
  const _Tile(this.value, this.label, this.color);
  final String value, label;
  final Color color;

  @override
  Widget build(BuildContext context) => Panel(
        color: color,
        padding: const EdgeInsets.all(18),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(value, style: Studio.display(36, weight: FontWeight.w800, color: Studio.ink)),
          Text(label, style: const TextStyle(color: Studio.ink)),
        ]),
      );
}

class _TimelineSlot extends StatelessWidget {
  const _TimelineSlot({required this.slot, required this.onTapBooking});
  final Slot slot;
  final ValueChanged<Booking> onTapBooking;

  @override
  Widget build(BuildContext context) => Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        SizedBox(
          width: 64,
          child: Padding(
            padding: const EdgeInsets.only(top: 14),
            child: Text(fmtTime(slot.startsAt), style: const TextStyle(color: Studio.muted, fontSize: 12)),
          ),
        ),
        Expanded(
          child: slot.bookings.isEmpty
              ? Panel(child: Text('Open · ${slot.seatsLeft} seats', style: const TextStyle(color: Studio.dim)))
              : Column(children: [
                  for (final b in slot.bookings)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 6),
                      child: Panel(
                        color: kindColor(b.kind),
                        onTap: () => onTapBooking(b),
                        child: Row(children: [
                          Expanded(child: Text(b.studentName, style: const TextStyle(color: Studio.ink, fontWeight: FontWeight.w700))),
                          Text(b.kind == 'demo' ? 'Trial' : kindLabel(b.kind), style: const TextStyle(color: Studio.ink, fontSize: 12)),
                          if (b.status != 'confirmed') ...[const Gap(8), Tag.status(b.status)],
                        ]),
                      ),
                    ),
                ]),
        ),
      ]);
}
