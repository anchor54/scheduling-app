import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';

/// S-Profile: contact and guardian details save instantly; plan and teacher are managed by the studio.
class ProfileScreen extends StatefulWidget {
  const ProfileScreen({super.key});
  @override
  State<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends State<ProfileScreen> {
  late final Me _me = AppScope.read(context).me!;
  late final _name = TextEditingController(text: _me.user.name);
  late final _phone = TextEditingController(text: _me.user.phone);
  late final _address = TextEditingController(text: _me.student?.address ?? '');
  late final _gName = TextEditingController(text: _me.student?.guardianName ?? '');
  late final _gPhone = TextEditingController(text: _me.student?.guardianPhone ?? '');
  late final _gEmail = TextEditingController(text: _me.student?.guardianEmail ?? '');

  Future<void> _save() async {
    final session = AppScope.read(context);
    await runAction(context, () async {
      await session.api.patch('/me', {
        'name': _name.text,
        'phone': _phone.text,
        'address': _address.text,
        'guardian_name': _gName.text,
        'guardian_phone': _gPhone.text,
        'guardian_email': _gEmail.text,
      });
      await session.refresh();
    }, success: 'Saved');
  }

  @override
  Widget build(BuildContext context) {
    final session = AppScope.of(context);
    final sp = session.me?.student;
    return Scaffold(
      appBar: AppBar(title: const Text('Profile')),
      body: ListView(padding: const EdgeInsets.fromLTRB(20, 8, 20, 40), children: [
        TextField(controller: _name, decoration: const InputDecoration(labelText: 'Name')),
        const Gap(),
        TextField(controller: _phone, keyboardType: TextInputType.phone, decoration: const InputDecoration(labelText: 'Phone')),
        const Gap(),
        TextField(controller: _address, decoration: const InputDecoration(labelText: 'Address')),
        const SectionTitle('Guardian'),
        TextField(controller: _gName, decoration: const InputDecoration(labelText: 'Guardian name')),
        const Gap(),
        TextField(controller: _gPhone, keyboardType: TextInputType.phone, decoration: const InputDecoration(labelText: 'Guardian phone')),
        const Gap(),
        TextField(controller: _gEmail, keyboardType: TextInputType.emailAddress, decoration: const InputDecoration(labelText: 'Guardian email')),
        const Gap(16),
        FilledButton(onPressed: _save, child: const Text('Save')),
        const SectionTitle('Plan'),
        Panel(
          child: Row(children: [
            Expanded(child: Text('${sp?.monthlyBudget ?? 0} classes a month', style: const TextStyle(fontWeight: FontWeight.w600))),
            const Text('Managed by the studio', style: TextStyle(color: Studio.muted, fontSize: 12)),
          ]),
        ),
        const Gap(16),
        _Link('Requests', Icons.swap_horiz, () => const RequestsScreen()),
        _Link('Fees', Icons.receipt_long_outlined, () => const InvoicesScreen()),
        _Link('Leave the studio', Icons.logout, () => const WithdrawScreen(), danger: true),
        const Gap(16),
        OutlinedButton(
          onPressed: () async {
            Navigator.of(context).popUntil((r) => r.isFirst);
            await session.logout();
          },
          child: const Text('Sign out'),
        ),
      ]),
    );
  }
}

class _Link extends StatelessWidget {
  const _Link(this.label, this.icon, this.page, {this.danger = false});
  final String label;
  final IconData icon;
  final Widget Function() page;
  final bool danger;

  @override
  Widget build(BuildContext context) => ListTile(
        contentPadding: EdgeInsets.zero,
        leading: Icon(icon, color: danger ? Studio.coralText : Studio.cream),
        title: Text(label, style: TextStyle(color: danger ? Studio.coralText : Studio.cream)),
        trailing: const Icon(Icons.chevron_right, color: Studio.muted),
        onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => page())),
      );
}

/// S-Requests: pending and past requests, including weekly plans and teacher suggestions.
class RequestsScreen extends StatelessWidget {
  const RequestsScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Requests')),
        body: Loader<(List<WeeklyPlan>, List<ChangeRequest>)>(
          load: () async {
            final api = context.api;
            final plans = ((await api.get('/plans')) as List).map((e) => WeeklyPlan.fromJson(e as Map<String, dynamic>)).toList();
            final reqs = ((await api.get('/requests')) as List).map((e) => ChangeRequest.fromJson(e as Map<String, dynamic>)).toList();
            return (plans.reversed.toList(), reqs.reversed.toList());
          },
          builder: (context, data, reload) {
            final (plans, reqs) = data;
            return PageList(bottomPadding: 40, children: [
              const SectionTitle('Weekly classes'),
              if (plans.isEmpty) const Empty('No weekly requests.'),
              for (final p in plans) ...[
                Panel(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Row(children: [
                      Expanded(child: Text(p.pattern.map((x) => x.label).join(' · '), style: const TextStyle(fontWeight: FontWeight.w700))),
                      Tag.status(p.status),
                    ]),
                    Text('From ${p.startDate}', style: const TextStyle(color: Studio.muted)),
                    if (p.status == 'suggested') ...[
                      const Gap(),
                      Text('Your teacher suggests ${p.suggested.map((x) => x.label).join(' · ')}'),
                      const Gap(8),
                      Row(children: [
                        Expanded(
                          child: FilledButton(
                            onPressed: () async {
                              await runAction(context, () => context.api.post('/student/plans/${p.id}/suggestion', {'accept': true}),
                                  success: 'Weekly classes updated');
                              await reload();
                            },
                            child: const Text('Accept'),
                          ),
                        ),
                        const Gap(8),
                        Expanded(
                          child: OutlinedButton(
                            onPressed: () async {
                              await runAction(context, () => context.api.post('/student/plans/${p.id}/suggestion', {'accept': false}));
                              await reload();
                            },
                            child: const Text('Pick again'),
                          ),
                        ),
                      ]),
                    ],
                  ]),
                ),
                const Gap(8),
              ],
              const SectionTitle('Changes'),
              if (reqs.isEmpty) const Empty('No changes requested.'),
              for (final r in reqs) ...[
                Panel(
                  child: Row(children: [
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Text(r.label, style: const TextStyle(fontWeight: FontWeight.w700)),
                        Text('${r.approverRole == 'admin' ? 'Studio' : 'Teacher'} · ${fmtDay(r.createdAt)}', style: const TextStyle(color: Studio.muted)),
                      ]),
                    ),
                    Tag.status(r.status),
                  ]),
                ),
                const Gap(8),
              ],
            ]);
          },
        ),
      );
}

/// Fees, with Pay now. Hook a payment gateway in front of the pay call.
class InvoicesScreen extends StatelessWidget {
  const InvoicesScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Fees')),
        body: Loader<List<Invoice>>(
          load: () async => ((await context.api.get('/student/invoices')) as List).map((e) => Invoice.fromJson(e as Map<String, dynamic>)).toList(),
          builder: (context, list, reload) => PageList(bottomPadding: 40, children: [
            if (list.isEmpty) const Empty('No fees.'),
            for (final i in list.reversed) ...[
              Panel(
                child: Row(children: [
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(i.description.isEmpty ? 'Fee' : i.description, style: const TextStyle(fontWeight: FontWeight.w600)),
                      Text(i.paidAt == null ? 'Due ${i.dueDate}' : 'Paid ${fmtDay(i.paidAt!)}', style: const TextStyle(color: Studio.muted)),
                    ]),
                  ),
                  Text(i.rupees, style: Studio.display(18)),
                  const Gap(),
                  if (i.paidAt == null)
                    FilledButton(
                      style: FilledButton.styleFrom(minimumSize: const Size(88, 40)),
                      onPressed: () async {
                        final session = AppScope.read(context);
                        await runAction(context, () async {
                          await session.api.post('/invoices/${i.id}/pay');
                          await session.refresh();
                        }, success: 'Paid — thank you');
                        await reload();
                      },
                      child: const Text('Pay'),
                    ),
                ]),
              ),
              const Gap(8),
            ],
          ]),
        ),
      );
}

/// S-Withdraw: last class, reason, what happens next. Needs admin approval.
class WithdrawScreen extends StatefulWidget {
  const WithdrawScreen({super.key});
  @override
  State<WithdrawScreen> createState() => _WithdrawScreenState();
}

class _WithdrawScreenState extends State<WithdrawScreen> {
  DateTime _last = DateTime.now().add(const Duration(days: 7));
  final _reason = TextEditingController();

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Leave the studio')),
        body: ListView(padding: const EdgeInsets.all(20), children: [
          const Text(
              'The studio reviews requests to leave. Once approved, classes after your last class are cancelled and your weekly times are released.',
              style: TextStyle(color: Studio.text2, height: 1.5)),
          const Gap(20),
          Panel(
            onTap: () async {
              final d = await showDatePicker(
                  context: context, firstDate: DateTime.now(), lastDate: DateTime.now().add(const Duration(days: 180)), initialDate: _last);
              if (d != null) setState(() => _last = d);
            },
            child: Row(children: [
              const Expanded(child: Text('Last class', style: TextStyle(color: Studio.muted))),
              Text(fmtDay(_last), style: const TextStyle(fontWeight: FontWeight.w600)),
            ]),
          ),
          const Gap(),
          TextField(controller: _reason, maxLines: 3, decoration: const InputDecoration(hintText: 'Reason (optional)')),
          const Gap(24),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Studio.coral),
            onPressed: () async {
              final ok = await runAction(context, () => context.api.post('/me/withdraw', {'last_class': fmtYmd(_last), 'reason': _reason.text}),
                  success: 'Request sent to the studio');
              if (ok && context.mounted) Navigator.pop(context);
            },
            child: const Text('Send request'),
          ),
        ]),
      );
}
