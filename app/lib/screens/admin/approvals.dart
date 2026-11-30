import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';

/// Ad-Approvals: enrolments, teacher applications, withdrawals and over-limit change requests (F2-A-Approvals).
class ApprovalsScreen extends StatelessWidget {
  const ApprovalsScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<(List<Application>, List<ChangeRequest>)>(
            load: () async {
              final q = await context.api.get('/admin/approvals') as Map<String, dynamic>;
              return (
                (q['applications'] as List).map((e) => Application.fromJson(e as Map<String, dynamic>)).toList(),
                (q['requests'] as List).map((e) => ChangeRequest.fromJson(e as Map<String, dynamic>)).toList(),
              );
            },
            builder: (context, data, reload) {
              final (apps, reqs) = data;
              return PageList(children: [
                Text('Approvals', style: Studio.display(30)),
                const Gap(16),
                if (apps.isEmpty && reqs.isEmpty) const Empty('Nothing waiting.'),
                for (final a in apps) ...[
                  Panel(
                    color: switch (a.kind) { 'enrollment' => Studio.lavender, 'teacher' => Studio.mint, _ => Studio.coral },
                    padding: const EdgeInsets.all(18),
                    onTap: () async {
                      await Navigator.push(context, MaterialPageRoute(builder: (_) => ApplicationReviewScreen(id: a.id)));
                      await reload();
                    },
                    child: Row(children: [
                      Expanded(
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          Text(a.user?.name ?? 'User ${a.userId}', style: Studio.display(18, color: Studio.ink)),
                          Text('${a.label} · ${fmtDay(a.createdAt)}', style: const TextStyle(color: Studio.ink)),
                        ]),
                      ),
                      if (a.status == 'action_needed') const Tag('Waiting on them', color: Studio.ink, textColor: Studio.cream),
                      const Icon(Icons.chevron_right, color: Studio.ink),
                    ]),
                  ),
                  const Gap(10),
                ],
                if (reqs.isNotEmpty) const SectionTitle('Over the monthly limit'),
                for (final r in reqs) ...[
                  _RequestCard(request: r, onDone: reload),
                  const Gap(10),
                ],
              ]);
            },
          ),
        ),
      );
}

/// F2-A-Review: an over-limit change with who it affects.
class _RequestCard extends StatelessWidget {
  const _RequestCard({required this.request, required this.onDone});
  final ChangeRequest request;
  final Future<void> Function() onDone;

  Future<String> _describe(BuildContext context) async {
    final api = context.api;
    if (request.bookingId != null) {
      final b = Booking.fromJson(await api.get('/bookings/${request.bookingId}') as Map<String, dynamic>);
      return '${b.studentName} · ${kindLabel(b.kind)} ${fmtDayTime(b.startsAt)} with ${b.teacherName}';
    }
    final edit = request.payload['edit'] as Map<String, dynamic>? ?? {};
    final scope = edit['scope'] == 'following' ? 'this and following' : 'one slot';
    return edit['cancel'] == true ? 'Cancel slot #${request.slotId} ($scope)' : 'Move slot #${request.slotId} to ${edit['date']} ${edit['start']} ($scope)';
  }

  @override
  Widget build(BuildContext context) => Panel(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(child: Text(request.label, style: const TextStyle(fontWeight: FontWeight.w700))),
            Text(fmtDay(request.createdAt), style: const TextStyle(color: Studio.muted, fontSize: 12)),
          ]),
          const Gap(4),
          FutureBuilder<String>(
            future: _describe(context),
            builder: (_, s) => Text(s.data ?? '…', style: const TextStyle(color: Studio.text2)),
          ),
          const Gap(12),
          Row(children: [
            Expanded(
              child: FilledButton(
                style: FilledButton.styleFrom(minimumSize: const Size.fromHeight(44)),
                onPressed: () async {
                  await runAction(context, () => context.api.post('/requests/${request.id}/decide', {'approve': true}), success: 'Approved');
                  await onDone();
                },
                child: const Text('Approve'),
              ),
            ),
            const Gap(8),
            Expanded(
              child: OutlinedButton(
                onPressed: () async {
                  await runAction(context, () => context.api.post('/requests/${request.id}/decide', {'approve': false}), success: 'Declined');
                  await onDone();
                },
                child: const Text('Decline'),
              ),
            ),
          ]),
        ]),
      );
}

/// Ad-EnrollReview / Ad-TeacherReview / withdrawals: approve, request info (Ad-RequestInfo) or decline.
class ApplicationReviewScreen extends StatelessWidget {
  const ApplicationReviewScreen({super.key, required this.id});
  final int id;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(),
        body: Loader<(Application, String)>(
          load: () async {
            final api = context.api;
            final a = Application.fromJson(await api.get('/admin/applications/$id') as Map<String, dynamic>);
            var teacher = '';
            if (a.kind == 'enrollment' && a.payload['teacher_id'] != null) {
              final t = await api.get('/teachers/${a.payload['teacher_id']}') as Map<String, dynamic>;
              teacher = t['name'] as String;
            }
            return (a, teacher);
          },
          builder: (context, data, reload) {
            final (a, teacherName) = data;
            final p = a.payload;
            Future<void> decide(String decision, {String message = ''}) async {
              final ok = await runAction(context, () => context.api.post('/admin/applications/$id/decide', {'decision': decision, 'message': message}),
                  success: switch (decision) { 'approve' => 'Approved', 'decline' => 'Declined', _ => 'Request sent' });
              if (ok && context.mounted) Navigator.pop(context);
            }

            return PageList(bottomPadding: 40, children: [
              Text(a.label, style: const TextStyle(color: Studio.muted)),
              Text(a.user?.name ?? '', style: Studio.display(30)),
              Text([a.user?.email, a.user?.phone].whereType<String>().where((x) => x.isNotEmpty).join(' · '),
                  style: const TextStyle(color: Studio.muted)),
              const Gap(20),
              if (a.kind == 'enrollment') ...[
                _Row('Teacher', teacherName),
                _Row('Weekly times', ((p['pattern'] as List?) ?? []).map((x) => PlanSlot.fromJson(x as Map<String, dynamic>).label).join(', ')),
                _Row('Classes per month', '${p['classes_per_month']}'),
                _Row('Start', '${p['start_date']}'),
                const Gap(8),
                const Text('Trial was taken with this teacher — the server checks before accepting.', style: TextStyle(color: Studio.muted)),
              ],
              if (a.kind == 'teacher') ...[
                _Row('ID document', '${p['id_document_url'] ?? '—'}'),
                const Gap(8),
                const Text('Check documents and hold the interview before approving.', style: TextStyle(color: Studio.muted)),
              ],
              if (a.kind == 'withdrawal') ...[
                _Row('Role', '${p['role']}'),
                _Row('Last class', '${p['last_class']}'),
                _Row('Reason', '${p['reason'] == '' ? '—' : p['reason']}'),
                const Gap(8),
                const Text('Approving cancels every class after today and releases their weekly times.', style: TextStyle(color: Studio.muted)),
              ],
              if (a.infoRequest.isNotEmpty) ...[
                const SectionTitle('Asked for'),
                Text(a.infoRequest),
              ],
              if (a.response.isNotEmpty) ...[
                const SectionTitle('Their reply'),
                Text(a.response),
              ],
              const Gap(24),
              FilledButton(onPressed: () => decide('approve'), child: const Text('Approve')),
              const Gap(8),
              OutlinedButton(
                onPressed: () async {
                  final msg = await _ask(context);
                  if (msg != null && msg.isNotEmpty) await decide('request_info', message: msg);
                },
                child: const Text('Request info'),
              ),
              const Gap(8),
              TextButton(onPressed: () => decide('decline'), child: const Text('Decline', style: TextStyle(color: Studio.coralText))),
            ]);
          },
        ),
      );

  static Future<String?> _ask(BuildContext context) {
    final text = TextEditingController();
    return showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      builder: (c) => Padding(
        padding: EdgeInsets.fromLTRB(20, 20, 20, 20 + MediaQuery.of(c).viewInsets.bottom),
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('What do they need to send?', style: Studio.display(20)),
          const Gap(),
          Wrap(spacing: 8, children: [
            for (final s in ['Registration fee', 'Signed guardian form', 'ID document'])
              ActionChip(label: Text(s), onPressed: () => text.text = text.text.isEmpty ? s : '${text.text}, $s'),
          ]),
          const Gap(),
          TextField(controller: text, maxLines: 3, decoration: const InputDecoration(hintText: 'Or ask a question')),
          const Gap(16),
          FilledButton(onPressed: () => Navigator.pop(c, text.text.trim()), child: const Text('Send')),
        ]),
      ),
    );
  }
}

class _Row extends StatelessWidget {
  const _Row(this.label, this.value);
  final String label, value;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          SizedBox(width: 140, child: Text(label, style: const TextStyle(color: Studio.muted))),
          Expanded(child: Text(value, style: const TextStyle(fontWeight: FontWeight.w600))),
        ]),
      );
}
