import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';

String _hhmm(TimeOfDay t) => '${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}';

/// F2-T-Calendar: Day / Week / Month with arrows either side of the date. Tap a slot to edit it.
class CalendarScreen extends StatefulWidget {
  const CalendarScreen({super.key, this.standalone = false});
  final bool standalone;
  @override
  State<CalendarScreen> createState() => _CalendarScreenState();
}

enum _View { day, week, month }

class _CalendarScreenState extends State<CalendarScreen> {
  _View _view = _View.week;
  DateTime _anchor = DateTime.now();
  Key _key = UniqueKey();

  (DateTime, DateTime) get _range {
    final a = DateTime(_anchor.year, _anchor.month, _anchor.day);
    switch (_view) {
      case _View.day:
        return (a, a.add(const Duration(days: 1)));
      case _View.week:
        final monday = a.subtract(Duration(days: a.weekday - 1));
        return (monday, monday.add(const Duration(days: 7)));
      case _View.month:
        final first = DateTime(a.year, a.month, 1);
        return (first, DateTime(a.year, a.month + 1, 1));
    }
  }

  void _step(int dir) => setState(() {
        switch (_view) {
          case _View.day:
            _anchor = _anchor.add(Duration(days: dir));
          case _View.week:
            _anchor = _anchor.add(Duration(days: 7 * dir));
          case _View.month:
            _anchor = DateTime(_anchor.year, _anchor.month + dir, 1);
        }
        _key = UniqueKey();
      });

  String get _title {
    final (from, to) = _range;
    switch (_view) {
      case _View.day:
        return DateFormat('EEE d MMM').format(from);
      case _View.week:
        return '${DateFormat('d MMM').format(from)} – ${DateFormat('d MMM').format(to.subtract(const Duration(days: 1)))}';
      case _View.month:
        return DateFormat('MMMM yyyy').format(from);
    }
  }

  @override
  Widget build(BuildContext context) {
    final (from, to) = _range;
    final body = Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 0),
        child: Row(children: [
          Expanded(child: Text('My slots', style: Studio.display(30))),
          FilledButton.icon(
            style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
            onPressed: () async {
              await Navigator.push(context, MaterialPageRoute(builder: (_) => const NewSlotsScreen()));
              setState(() => _key = UniqueKey());
            },
            icon: const Icon(Icons.add),
            label: const Text('New slots'),
          ),
        ]),
      ),
      const Gap(12),
      SegmentedButton<_View>(
        segments: const [
          ButtonSegment(value: _View.day, label: Text('Day')),
          ButtonSegment(value: _View.week, label: Text('Week')),
          ButtonSegment(value: _View.month, label: Text('Month')),
        ],
        selected: {_view},
        showSelectedIcon: false,
        onSelectionChanged: (s) => setState(() {
          _view = s.first;
          _key = UniqueKey();
        }),
      ),
      Row(children: [
        IconButton(onPressed: () => _step(-1), icon: const Icon(Icons.chevron_left)),
        Expanded(child: Text(_title, textAlign: TextAlign.center, style: const TextStyle(fontWeight: FontWeight.w600))),
        IconButton(onPressed: () => _step(1), icon: const Icon(Icons.chevron_right)),
      ]),
      Expanded(
        child: Loader<List<Slot>>(
          key: _key,
          load: () async => ((await context.api.get('/teacher/slots', {'from': fmtYmd(from), 'to': fmtYmd(to)})) as List)
              .map((e) => Slot.fromJson(e as Map<String, dynamic>))
              .toList(),
          builder: (context, slots, reload) {
            final children = <Widget>[];
            DateTime? day;
            for (final s in slots) {
              if (day == null || !sameDay(day, s.startsAt)) {
                day = s.startsAt;
                children.add(Padding(
                  padding: const EdgeInsets.only(top: 16, bottom: 8),
                  child: Text(relativeDay(s.startsAt), style: const TextStyle(color: Studio.muted, fontWeight: FontWeight.w600)),
                ));
              }
              children.add(Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: SlotTile(
                  slot: s,
                  onTap: () async {
                    await Navigator.push(context, MaterialPageRoute(builder: (_) => EditSlotScreen(slot: s)));
                    await reload();
                  },
                ),
              ));
            }
            if (children.isEmpty) children.add(const Empty('No slots. Tap New slots to publish some.'));
            return PageList(children: children);
          },
        ),
      ),
    ]);
    return Scaffold(
      appBar: widget.standalone ? AppBar() : null,
      body: SafeArea(bottom: false, top: !widget.standalone, child: body),
    );
  }
}

class SlotTile extends StatelessWidget {
  const SlotTile({super.key, required this.slot, this.onTap});
  final Slot slot;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final booked = slot.bookings.isNotEmpty;
    final kind = booked ? slot.bookings.first.kind : '';
    return Panel(
      color: booked ? kindColor(kind) : Studio.card,
      onTap: onTap,
      child: Row(children: [
        Text('${fmtTime(slot.startsAt)}–${fmtTime(slot.endsAt)}',
            style: TextStyle(fontWeight: FontWeight.w700, color: booked ? Studio.ink : Studio.cream)),
        const Gap(),
        Expanded(
          child: Text(
            booked ? slot.bookings.map((b) => b.studentName.split(' ').first).join(', ') : 'Open',
            style: TextStyle(color: booked ? Studio.ink : Studio.dim),
            overflow: TextOverflow.ellipsis,
          ),
        ),
        Text('${slot.seatsLeft}/${slot.seats} free', style: TextStyle(color: booked ? Studio.ink : Studio.muted, fontSize: 12)),
      ]),
    );
  }
}

/// F2-T-Block → F2-T-BlockPreview (→ F2-T-Clash): days, start and end time, repeat, an end date.
/// Seats are the studio default and aren't asked.
class NewSlotsScreen extends StatefulWidget {
  const NewSlotsScreen({super.key});
  @override
  State<NewSlotsScreen> createState() => _NewSlotsScreenState();
}

class _NewSlotsScreenState extends State<NewSlotsScreen> {
  final _days = <int>{};
  TimeOfDay _start = const TimeOfDay(hour: 16, minute: 0);
  TimeOfDay _end = const TimeOfDay(hour: 19, minute: 0);
  int _minutes = 45;
  bool _repeat = true;
  DateTime _from = DateTime.now().add(const Duration(days: 1));
  DateTime _until = DateTime.now().add(const Duration(days: 56));

  Map<String, dynamic> get _body => {
        'weekdays': _days.toList(),
        'start_time': _hhmm(_start),
        'end_time': _hhmm(_end),
        'slot_minutes': _minutes,
        'from': fmtYmd(_from),
        'until': _repeat ? fmtYmd(_until) : fmtYmd(_from),
      };

  Future<void> _pickTime(bool start) async {
    final t = await showTimePicker(context: context, initialTime: start ? _start : _end);
    if (t != null) setState(() => start ? _start = t : _end = t);
  }

  Future<void> _pickDate(bool from) async {
    final d = await showDatePicker(
      context: context,
      firstDate: DateTime.now(),
      lastDate: DateTime.now().add(const Duration(days: 365)),
      initialDate: from ? _from : _until,
    );
    if (d != null) setState(() => from ? _from = d : _until = d);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('New slots')),
        body: ListView(padding: const EdgeInsets.fromLTRB(20, 8, 20, 40), children: [
          const Text('Days', style: TextStyle(color: Studio.muted)),
          const Gap(8),
          Wrap(spacing: 8, children: [
            for (var d = 1; d <= 7; d++)
              FilterChip(
                label: Text(weekdayNames[d % 7], style: TextStyle(color: _days.contains(d % 7) ? Studio.ink : Studio.cream)),
                selected: _days.contains(d % 7),
                onSelected: (v) => setState(() => v ? _days.add(d % 7) : _days.remove(d % 7)),
              ),
          ]),
          const Gap(20),
          Row(children: [
            Expanded(child: _Field('Start', _start.format(context), () => _pickTime(true))),
            const Gap(),
            Expanded(child: _Field('End', _end.format(context), () => _pickTime(false))),
          ]),
          const Gap(),
          const Text('Lesson length', style: TextStyle(color: Studio.muted)),
          const Gap(8),
          Wrap(spacing: 8, children: [
            for (final m in [30, 45, 60, 90])
              ChoiceChip(
                label: Text('$m min', style: TextStyle(color: _minutes == m ? Studio.ink : Studio.cream)),
                selected: _minutes == m,
                onSelected: (_) => setState(() => _minutes = m),
              ),
          ]),
          const Gap(20),
          _Field(_repeat ? 'Starting' : 'Date', fmtDay(_from), () => _pickDate(true)),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('Repeat every week'),
            value: _repeat,
            onChanged: (v) => setState(() => _repeat = v),
          ),
          if (_repeat) _Field('Until', fmtDay(_until), () => _pickDate(false)),
          const Gap(24),
          FilledButton(
            onPressed: _days.isEmpty && _repeat
                ? null
                : () => Navigator.push(context, MaterialPageRoute(builder: (_) => _SlotsPreviewScreen(body: _body))),
            child: const Text('Preview'),
          ),
        ]),
      );
}

class _Field extends StatelessWidget {
  const _Field(this.label, this.value, this.onTap);
  final String label, value;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Panel(
        color: Studio.raised,
        onTap: onTap,
        child: Row(children: [
          Expanded(child: Text(label, style: const TextStyle(color: Studio.muted))),
          Text(value, style: const TextStyle(fontWeight: FontWeight.w600)),
        ]),
      );
}

class _SlotsPreviewScreen extends StatefulWidget {
  const _SlotsPreviewScreen({required this.body});
  final Map<String, dynamic> body;
  @override
  State<_SlotsPreviewScreen> createState() => _SlotsPreviewScreenState();
}

class _SlotsPreviewScreenState extends State<_SlotsPreviewScreen> {
  bool _busy = false;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Preview')),
        body: Loader<Map<String, dynamic>>(
          load: () async => await context.api.post('/teacher/slots/preview', widget.body) as Map<String, dynamic>,
          builder: (context, res, _) {
            final slots = ((res['slots'] as List?) ?? []).map((e) => Slot.fromJson(e as Map<String, dynamic>)).toList();
            final clashes = (res['clashes'] as List?) ?? [];
            final replaced = ((res['replaced'] as List?) ?? []).length;
            return PageList(children: [
              Text('${slots.length} slots', style: Studio.display(30)),
              if (replaced > 0) Text('$replaced empty slots in the way will be replaced.', style: const TextStyle(color: Studio.muted)),
              if (clashes.isNotEmpty) ...[
                const Gap(16),
                Callout('${clashes.length} time${clashes.length == 1 ? '' : 's'} clash with booked slots and will be skipped.'),
                const Gap(8),
                for (final c in clashes)
                  Builder(builder: (context) {
                    final m = c as Map<String, dynamic>;
                    final ex = Slot.fromJson(m['existing'] as Map<String, dynamic>);
                    final who = ((m['students'] as List?) ?? []).map((s) => (s as Map<String, dynamic>)['student_name']).join(', ');
                    return Padding(
                      padding: const EdgeInsets.only(bottom: 6),
                      child: Panel(color: Studio.coralTint, child: Text('${fmtDayTime(ex.startsAt)} — $who', style: const TextStyle(color: Studio.coralText))),
                    );
                  }),
              ],
              const Gap(16),
              for (final s in slots.take(60))
                Padding(
                  padding: const EdgeInsets.only(bottom: 6),
                  child: Text('${fmtDay(s.startsAt)}  ${fmtTime(s.startsAt)}–${fmtTime(s.endsAt)}'),
                ),
              if (slots.length > 60) Text('…and ${slots.length - 60} more', style: const TextStyle(color: Studio.muted)),
            ]);
          },
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(
              onPressed: _busy
                  ? null
                  : () async {
                      setState(() => _busy = true);
                      final ok = await runAction(context, () => context.api.post('/teacher/slots', widget.body), success: 'Slots published');
                      if (!context.mounted) return;
                      setState(() => _busy = false);
                      if (ok) {
                        Navigator.pop(context);
                        Navigator.pop(context);
                      }
                    },
              child: const Text('Publish'),
            ),
          ),
        ),
      );
}

/// F2-T-EditScope → F2-T-Review: change time, date or recurrence, or cancel; this slot only or this and following.
class EditSlotScreen extends StatefulWidget {
  const EditSlotScreen({super.key, required this.slot});
  final Slot slot;
  @override
  State<EditSlotScreen> createState() => _EditSlotScreenState();
}

class _EditSlotScreenState extends State<EditSlotScreen> {
  late DateTime _date = widget.slot.startsAt;
  late TimeOfDay _start = TimeOfDay.fromDateTime(widget.slot.startsAt);
  late TimeOfDay _end = TimeOfDay.fromDateTime(widget.slot.endsAt);
  bool _following = false;
  bool _cancel = false;

  Map<String, dynamic> get _body => {
        'scope': _following ? 'following' : 'one',
        'cancel': _cancel,
        if (!_cancel) ...{'date': fmtYmd(_date), 'start': _hhmm(_start), 'end': _hhmm(_end)},
      };

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Edit slot')),
        body: ListView(padding: const EdgeInsets.fromLTRB(20, 8, 20, 40), children: [
          Text(fmtDayTime(widget.slot.startsAt), style: Studio.display(24)),
          const Gap(16),
          SegmentedButton<bool>(
            segments: const [ButtonSegment(value: false, label: Text('Change')), ButtonSegment(value: true, label: Text('Cancel'))],
            selected: {_cancel},
            showSelectedIcon: false,
            onSelectionChanged: (s) => setState(() => _cancel = s.first),
          ),
          const Gap(16),
          if (!_cancel) ...[
            _Field('Date', fmtDay(_date), () async {
              final d = await showDatePicker(
                  context: context, firstDate: DateTime.now(), lastDate: DateTime.now().add(const Duration(days: 365)), initialDate: _date);
              if (d != null) setState(() => _date = d);
            }),
            const Gap(),
            Row(children: [
              Expanded(
                child: _Field('Start', _start.format(context), () async {
                  final t = await showTimePicker(context: context, initialTime: _start);
                  if (t != null) setState(() => _start = t);
                }),
              ),
              const Gap(),
              Expanded(
                child: _Field('End', _end.format(context), () async {
                  final t = await showTimePicker(context: context, initialTime: _end);
                  if (t != null) setState(() => _end = t);
                }),
              ),
            ]),
            const Gap(),
          ],
          const Text('Apply to', style: TextStyle(color: Studio.muted)),
          const Gap(8),
          SegmentedButton<bool>(
            segments: const [
              ButtonSegment(value: false, label: Text('This slot only')),
              ButtonSegment(value: true, label: Text('This and following')),
            ],
            selected: {_following},
            showSelectedIcon: false,
            onSelectionChanged: (s) => setState(() => _following = s.first),
          ),
          if (_following)
            const Padding(
              padding: EdgeInsets.only(top: 8),
              child: Text('Same weekday and time, from this date on', style: TextStyle(color: Studio.muted)),
            ),
          const Gap(24),
          FilledButton(
            onPressed: () => Navigator.push(
                context, MaterialPageRoute(builder: (_) => _EditReviewScreen(slotId: widget.slot.id, body: _body))),
            child: const Text('Review'),
          ),
        ]),
      );
}

/// F2-T-Review: who is affected before saving, and the change count (shown only now).
class _EditReviewScreen extends StatelessWidget {
  const _EditReviewScreen({required this.slotId, required this.body});
  final int slotId;
  final Map<String, dynamic> body;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Review')),
        body: Loader<Map<String, dynamic>>(
          load: () async => await context.api.patch('/teacher/slots/$slotId?dry_run=1', body) as Map<String, dynamic>,
          builder: (context, res, _) {
            final affected = ((res['affected'] as List?) ?? const []).cast<Map<String, dynamic>>();
            final a = Allowance.fromJson(res['allowance'] as Map<String, dynamic>);
            final counts = (res['counts_as'] as int) > 0;
            final needsAdmin = res['needs_admin'] as bool;
            final students = <String>{
              for (final x in affected)
                for (final s in (x['students'] as List? ?? const [])) (s as Map<String, dynamic>)['student_name'] as String,
            };
            return PageList(children: [
              Text(body['cancel'] == true ? 'Cancel ${affected.length} slot${affected.length == 1 ? '' : 's'}' : 'Move ${affected.length} slot${affected.length == 1 ? '' : 's'}',
                  style: Studio.display(28)),
              const Gap(12),
              if (!counts)
                const Callout('No one is booked — this change is free.', positive: true)
              else if (needsAdmin)
                Callout("You've used all ${a.limit} changes this month. This goes to the studio for approval.")
              else
                Callout('Uses 1 of your ${a.left} remaining changes this month.', positive: true),
              const SectionTitle('Affected students'),
              if (students.isEmpty) const Empty('None.'),
              for (final s in students) Padding(padding: const EdgeInsets.only(bottom: 6), child: Text('• $s')),
              const Gap(8),
              if (students.isNotEmpty)
                Text(body['cancel'] == true
                        ? "They'll be told, the class won't count, and they can book a make-up."
                        : "They'll be told their class moved.",
                    style: const TextStyle(color: Studio.muted)),
            ]);
          },
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(
              onPressed: () async {
                var msg = 'Saved';
                final ok = await runAction(context, () async {
                  final res = await context.api.patch('/teacher/slots/$slotId', body) as Map<String, dynamic>;
                  if (res['needs_admin'] == true) msg = 'Sent to the studio for approval';
                });
                if (ok && context.mounted) {
                  ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
                  Navigator.of(context)
                    ..pop()
                    ..pop();
                }
              },
              child: const Text('Confirm'),
            ),
          ),
        ),
      );
}

/// F2-T-Monthly: month summary of slots and changes used.
class MonthSummaryScreen extends StatelessWidget {
  const MonthSummaryScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('This month')),
        body: Loader<Map<String, dynamic>>(
          load: () async => await context.api.get('/teacher/month') as Map<String, dynamic>,
          builder: (context, m, _) {
            final a = Allowance.fromJson(m['allowance'] as Map<String, dynamic>);
            return PageList(children: [
              Text(m['month'] as String, style: const TextStyle(color: Studio.muted)),
              const Gap(16),
              Row(children: [
                Expanded(child: _Big('${m['slots']}', 'slots', Studio.lavender)),
                const Gap(),
                Expanded(child: _Big('${m['booked_seats']}', 'seats booked', Studio.mint)),
              ]),
              const Gap(),
              Row(children: [
                Expanded(child: _Big('${m['open_seats']}', 'seats open', Studio.raised)),
                const Gap(),
                Expanded(child: _Big('${a.used}/${a.limit}', 'changes used', Studio.coral)),
              ]),
            ]);
          },
        ),
      );
}

class _Big extends StatelessWidget {
  const _Big(this.value, this.label, this.color);
  final String value, label;
  final Color color;
  @override
  Widget build(BuildContext context) {
    final fg = color == Studio.raised ? Studio.cream : Studio.ink;
    return Panel(
      color: color,
      padding: const EdgeInsets.all(18),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(value, style: Studio.display(32, weight: FontWeight.w800, color: fg)),
        Text(label, style: TextStyle(color: fg)),
      ]),
    );
  }
}
