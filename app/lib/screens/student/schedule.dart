import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import 'session_screen.dart';

/// S-Schedule: week or month of upcoming classes, colour-coded weekly / make-up / demo.
class ScheduleScreen extends StatefulWidget {
  const ScheduleScreen({super.key});
  @override
  State<ScheduleScreen> createState() => _ScheduleScreenState();
}

class _ScheduleScreenState extends State<ScheduleScreen> {
  bool _month = false;
  int _page = 0; // weeks or months from now
  Key _key = UniqueKey();

  (DateTime, DateTime) get _range {
    final now = DateTime.now();
    if (_month) {
      final from = DateTime(now.year, now.month + _page, 1);
      return (from, DateTime(from.year, from.month + 1, 1));
    }
    final monday = DateTime(now.year, now.month, now.day).subtract(Duration(days: now.weekday - 1)).add(Duration(days: 7 * _page));
    return (monday, monday.add(const Duration(days: 7)));
  }

  void _go(int delta) => setState(() {
        _page += delta;
        _key = UniqueKey();
      });

  @override
  Widget build(BuildContext context) {
    final (from, to) = _range;
    final title = _month ? DateFormat('MMMM yyyy').format(from) : '${DateFormat('d MMM').format(from)} – ${DateFormat('d MMM').format(to.subtract(const Duration(days: 1)))}';
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 8, 20, 0),
            child: Row(children: [
              Expanded(child: Text('Schedule', style: Studio.display(30))),
              SegmentedButton<bool>(
                segments: const [ButtonSegment(value: false, label: Text('Week')), ButtonSegment(value: true, label: Text('Month'))],
                selected: {_month},
                showSelectedIcon: false,
                onSelectionChanged: (s) => setState(() {
                  _month = s.first;
                  _page = 0;
                  _key = UniqueKey();
                }),
              ),
            ]),
          ),
          Row(children: [
            IconButton(onPressed: () => _go(-1), icon: const Icon(Icons.chevron_left)),
            Expanded(child: Text(title, textAlign: TextAlign.center, style: const TextStyle(fontWeight: FontWeight.w600))),
            IconButton(onPressed: () => _go(1), icon: const Icon(Icons.chevron_right)),
          ]),
          Expanded(
            child: Loader<List<Booking>>(
              key: _key,
              load: () async => ((await context.api.get('/bookings', {
                'from': fmtYmd(from),
                'to': fmtYmd(to),
                'status': 'pending,confirmed,attended,missed',
              })) as List)
                  .map((e) => Booking.fromJson(e as Map<String, dynamic>))
                  .toList(),
              builder: (context, list, reload) => BookingDayList(
                bookings: list,
                onTap: (b) async {
                  await Navigator.push(context, MaterialPageRoute(builder: (_) => SessionScreen(bookingId: b.id)));
                  await reload();
                },
              ),
            ),
          ),
        ]),
      ),
    );
  }
}

/// Bookings grouped under day headings.
class BookingDayList extends StatelessWidget {
  const BookingDayList({super.key, required this.bookings, required this.onTap, this.showStudent = false});
  final List<Booking> bookings;
  final ValueChanged<Booking> onTap;
  final bool showStudent;

  @override
  Widget build(BuildContext context) {
    final children = <Widget>[];
    DateTime? day;
    for (final b in bookings) {
      if (day == null || !sameDay(day, b.startsAt)) {
        day = b.startsAt;
        children.add(Padding(
          padding: const EdgeInsets.only(top: 16, bottom: 8),
          child: Text(relativeDay(b.startsAt), style: const TextStyle(color: Studio.muted, fontWeight: FontWeight.w600)),
        ));
      }
      children.add(Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: ClassCard(booking: b, showStudent: showStudent, onTap: () => onTap(b)),
      ));
    }
    if (children.isEmpty) children.add(const Empty('No classes in this period.'));
    return PageList(children: children);
  }
}
