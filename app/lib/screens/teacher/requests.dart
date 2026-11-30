import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../onboarding/enrollment.dart';

class _Inbox {
  _Inbox(this.bookings, this.plans, this.requests, this.students, this.history);
  final List<Booking> bookings;
  final List<WeeklyPlan> plans;
  final List<ChangeRequest> requests;
  final Map<int, String> students;
  final List<ChangeRequest> history;
}

/// T-Requests: trials, make-ups and paid extras; weekly plan requests (F1-T-Request); reschedules. History tab.
class TeacherRequestsScreen extends StatefulWidget {
  const TeacherRequestsScreen({super.key});
  @override
  State<TeacherRequestsScreen> createState() => _TeacherRequestsScreenState();
}

class _TeacherRequestsScreenState extends State<TeacherRequestsScreen> {
  bool _history = false;

  Future<_Inbox> _load() async {
    final api = context.api;
    final j = await api.get('/teacher/inbox') as Map<String, dynamic>;
    final bookings = (j['bookings'] as List).map((e) => Booking.fromJson(e as Map<String, dynamic>)).toList();
    final plans = (j['plans'] as List).map((e) => WeeklyPlan.fromJson(e as Map<String, dynamic>)).toList();
    final reqs = (j['requests'] as List).map((e) => ChangeRequest.fromJson(e as Map<String, dynamic>)).toList();
    final all = ((await api.get('/requests')) as List).map((e) => ChangeRequest.fromJson(e as Map<String, dynamic>)).toList();
    final students = <int, String>{};
    for (final s in (await api.get('/teacher/students')) as List) {
      final u = (s as Map<String, dynamic>)['user'] as Map<String, dynamic>;
      students[u['id'] as int] = u['name'] as String;
    }
    return _Inbox(bookings, plans, reqs, students, all.where((r) => r.status != 'pending').toList().reversed.toList());
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<_Inbox>(
            load: _load,
            builder: (context, inbox, reload) {
              Future<void> act(Future<void> Function() f, String ok) async {
                await runAction(context, f, success: ok);
                await reload();
              }

              final api = context.api;
              final pendingCount = inbox.bookings.length + inbox.plans.length + inbox.requests.length;
              return PageList(children: [
                Row(children: [
                  Expanded(child: Text('Requests', style: Studio.display(30))),
                  SegmentedButton<bool>(
                    segments: [
                      ButtonSegment(value: false, label: Text('Open ($pendingCount)')),
                      const ButtonSegment(value: true, label: Text('History')),
                    ],
                    selected: {_history},
                    showSelectedIcon: false,
                    onSelectionChanged: (s) => setState(() => _history = s.first),
                  ),
                ]),
                const Gap(16),
                if (_history) ...[
                  if (inbox.history.isEmpty) const Empty('Nothing decided yet.'),
                  for (final r in inbox.history) ...[
                    Panel(
                      child: Row(children: [
                        Expanded(child: Text('${r.label} · ${fmtDay(r.createdAt)}')),
                        Tag.status(r.status),
                      ]),
                    ),
                    const Gap(8),
                  ],
                ] else ...[
                  if (pendingCount == 0) const Empty('All clear.'),
                  for (final b in inbox.bookings) ...[
                    _Card(
                      color: kindColor(b.kind),
                      title: '${b.studentName} · ${b.kind == 'demo' ? 'Trial' : kindLabel(b.kind)}${b.paidExtra ? ' (paid)' : ''}',
                      subtitle: fmtDayTime(b.startsAt),
                      onApprove: () => act(() => api.post('/teacher/bookings/${b.id}/decide', {'accept': true}), 'Confirmed'),
                      onDecline: () => act(() => api.post('/teacher/bookings/${b.id}/decide', {'accept': false}), 'Declined'),
                    ),
                    const Gap(10),
                  ],
                  for (final p in inbox.plans) ...[
                    _Card(
                      color: Studio.lavender,
                      title: '${inbox.students[p.studentId] ?? 'Student'} · Weekly classes',
                      subtitle: '${p.pattern.map((x) => x.label).join(' · ')} from ${p.startDate}',
                      onApprove: () => act(() => api.post('/teacher/plans/${p.id}/decide', {'decision': 'accept'}), 'Accepted'),
                      onDecline: () => act(() => api.post('/teacher/plans/${p.id}/decide', {'decision': 'decline'}), 'Declined'),
                      onSuggest: () async {
                        await Navigator.push(context, MaterialPageRoute(builder: (_) => SuggestTimesScreen(plan: p)));
                        await reload();
                      },
                    ),
                    const Gap(10),
                  ],
                  for (final r in inbox.requests) ...[
                    _Card(
                      color: Studio.raised,
                      dark: true,
                      title: '${inbox.students[r.requesterId] ?? 'Student'} · Reschedule',
                      subtitle: 'Wants to move a class (booking #${r.bookingId})',
                      onApprove: () => act(() => api.post('/requests/${r.id}/decide', {'approve': true}), 'Moved'),
                      onDecline: () => act(() => api.post('/requests/${r.id}/decide', {'approve': false}), 'Declined'),
                    ),
                    const Gap(10),
                  ],
                ],
              ]);
            },
          ),
        ),
      );
}

class _Card extends StatelessWidget {
  const _Card({
    required this.color,
    required this.title,
    required this.subtitle,
    required this.onApprove,
    required this.onDecline,
    this.onSuggest,
    this.dark = false,
  });
  final Color color;
  final String title, subtitle;
  final VoidCallback onApprove, onDecline;
  final VoidCallback? onSuggest;
  final bool dark;

  @override
  Widget build(BuildContext context) {
    final fg = dark ? Studio.cream : Studio.ink;
    return Panel(
      color: color,
      padding: const EdgeInsets.all(18),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(title, style: TextStyle(color: fg, fontWeight: FontWeight.w700, fontSize: 16)),
        Text(subtitle, style: TextStyle(color: fg)),
        const Gap(12),
        Row(children: [
          Expanded(
            child: FilledButton(
              style: FilledButton.styleFrom(backgroundColor: dark ? Studio.cream : Studio.ink, foregroundColor: dark ? Studio.ink : Studio.cream, minimumSize: const Size.fromHeight(44)),
              onPressed: onApprove,
              child: const Text('Accept'),
            ),
          ),
          if (onSuggest != null) ...[
            const Gap(8),
            Expanded(
              child: OutlinedButton(
                style: OutlinedButton.styleFrom(foregroundColor: fg, side: BorderSide(color: fg), minimumSize: const Size.fromHeight(44)),
                onPressed: onSuggest,
                child: const Text('Suggest'),
              ),
            ),
          ],
          const Gap(8),
          Expanded(
            child: OutlinedButton(
              style: OutlinedButton.styleFrom(foregroundColor: fg, side: BorderSide(color: fg), minimumSize: const Size.fromHeight(44)),
              onPressed: onDecline,
              child: const Text('Decline'),
            ),
          ),
        ]),
      ]),
    );
  }
}

/// F1-T-Suggest: propose other weekly times from your own open slots.
class SuggestTimesScreen extends StatefulWidget {
  const SuggestTimesScreen({super.key, required this.plan});
  final WeeklyPlan plan;
  @override
  State<SuggestTimesScreen> createState() => _SuggestTimesScreenState();
}

class _SuggestTimesScreenState extends State<SuggestTimesScreen> {
  Set<PlanSlot> _picked = {};

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Suggest times')),
        body: Loader<List<Slot>>(
          load: () async => ((await context.api.get('/teachers/${widget.plan.teacherId}/slots')) as List)
              .map((e) => Slot.fromJson(e as Map<String, dynamic>))
              .toList(),
          builder: (context, slots, _) => PageList(children: [
            Text('They asked for ${widget.plan.pattern.map((p) => p.label).join(' · ')}', style: const TextStyle(color: Studio.muted)),
            const Gap(16),
            WeeklyGrid(options: weeklyTimes(slots), selected: _picked, onChanged: (s) => setState(() => _picked = s)),
          ]),
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(
              onPressed: _picked.isEmpty
                  ? null
                  : () async {
                      final ok = await runAction(
                          context,
                          () => context.api.post('/teacher/plans/${widget.plan.id}/decide',
                              {'decision': 'suggest', 'suggested': _picked.map((p) => p.toJson()).toList()}),
                          success: 'Suggestion sent');
                      if (ok && context.mounted) Navigator.pop(context);
                    },
              child: const Text('Send suggestion'),
            ),
          ),
        ),
      );
}
