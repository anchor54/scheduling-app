import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../onboarding/instrument.dart';

/// App-Welcome: "I want to learn" or "I want to teach".
class WelcomeScreen extends StatelessWidget {
  const WelcomeScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Spacer(),
              Text('Studio', style: Studio.display(20, color: Studio.muted)),
              const Gap(8),
              Text('Music lessons,\nwithout the back-and-forth.', style: Studio.display(36, weight: FontWeight.w800)),
              const Gap(16),
              const Text('Book a free-to-try trial, then pick weekly times that suit you.',
                  style: TextStyle(color: Studio.text2, fontSize: 16)),
              const Spacer(),
              _RoleCard(
                color: Studio.lavender,
                title: 'I want to learn',
                subtitle: 'Find a teacher and book a 45-min trial',
                onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const InstrumentScreen())),
              ),
              const Gap(12),
              _RoleCard(
                color: Studio.mint,
                title: 'I want to teach',
                subtitle: 'Apply to join the studio',
                onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const TeacherApplyScreen())),
              ),
              const Gap(20),
              Center(
                child: TextButton(
                  onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const LoginScreen())),
                  child: const Text('I already have an account'),
                ),
              ),
            ]),
          ),
        ),
      );
}

class _RoleCard extends StatelessWidget {
  const _RoleCard({required this.color, required this.title, required this.subtitle, required this.onTap});
  final Color color;
  final String title, subtitle;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Panel(
        color: color,
        padding: const EdgeInsets.all(22),
        onTap: onTap,
        child: Row(children: [
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: Studio.display(22, color: Studio.ink)),
              const Gap(4),
              Text(subtitle, style: const TextStyle(color: Studio.ink)),
            ]),
          ),
          const Icon(Icons.arrow_forward, color: Studio.ink),
        ]),
      );
}

class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});
  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final _login = TextEditingController();
  final _password = TextEditingController();
  bool _busy = false;

  Future<void> _submit() async {
    setState(() => _busy = true);
    final ok = await runAction(context, () => AppScope.read(context).login(_login.text.trim(), _password.text));
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) Navigator.of(context).popUntil((r) => r.isFirst);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(),
        body: ListView(padding: const EdgeInsets.all(24), children: [
          Text('Welcome back', style: Studio.display(30)),
          const Gap(24),
          TextField(
            controller: _login,
            keyboardType: TextInputType.emailAddress,
            autofillHints: const [AutofillHints.email, AutofillHints.telephoneNumber],
            decoration: const InputDecoration(labelText: 'Email or phone'),
          ),
          const Gap(),
          TextField(
            controller: _password,
            obscureText: true,
            autofillHints: const [AutofillHints.password],
            decoration: const InputDecoration(labelText: 'Password'),
            onSubmitted: (_) => _submit(),
          ),
          const Gap(24),
          FilledButton(onPressed: _busy ? null : _submit, child: Text(_busy ? 'Signing in…' : 'Sign in')),
        ]),
      );
}

/// T-Apply: instruments, years teaching, qualifications and ID, weekly availability and a short bio.
class TeacherApplyScreen extends StatefulWidget {
  const TeacherApplyScreen({super.key});
  @override
  State<TeacherApplyScreen> createState() => _TeacherApplyScreenState();
}

class _TeacherApplyScreenState extends State<TeacherApplyScreen> {
  final _name = TextEditingController();
  final _email = TextEditingController();
  final _phone = TextEditingController();
  final _password = TextEditingController();
  final _years = TextEditingController();
  final _qual = TextEditingController();
  final _id = TextEditingController();
  final _bio = TextEditingController();
  final _instruments = <String>{};
  final _days = <int>{};
  final _from = TextEditingController(text: '16:00');
  final _to = TextEditingController(text: '20:00');
  bool _busy = false;

  static const _all = ['Piano', 'Guitar', 'Violin', 'Vocals', 'Drums'];

  Future<void> _submit() async {
    if (_instruments.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Pick at least one instrument')));
      return;
    }
    setState(() => _busy = true);
    final availability = {for (final d in _days) '$d': ['${_from.text}-${_to.text}']};
    final ok = await runAction(
        context,
        () => AppScope.read(context).register({
              'role': 'teacher',
              'name': _name.text,
              'email': _email.text,
              'phone': _phone.text,
              'password': _password.text,
              'instruments': _instruments.toList(),
              'years_teaching': int.tryParse(_years.text) ?? 0,
              'qualifications': _qual.text,
              'id_document_url': _id.text,
              'bio': _bio.text,
              'availability': availability,
            }));
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) Navigator.of(context).popUntil((r) => r.isFirst);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Apply to teach')),
        body: ListView(padding: const EdgeInsets.fromLTRB(24, 8, 24, 40), children: [
          TextField(controller: _name, decoration: const InputDecoration(labelText: 'Full name')),
          const Gap(),
          TextField(controller: _email, keyboardType: TextInputType.emailAddress, decoration: const InputDecoration(labelText: 'Email')),
          const Gap(),
          TextField(controller: _phone, keyboardType: TextInputType.phone, decoration: const InputDecoration(labelText: 'Phone')),
          const Gap(),
          TextField(controller: _password, obscureText: true, decoration: const InputDecoration(labelText: 'Password (8+ characters)')),
          const SectionTitle('Instruments'),
          Wrap(spacing: 8, runSpacing: 8, children: [
            for (final i in _all)
              FilterChip(
                label: Text(i, style: TextStyle(color: _instruments.contains(i) ? Studio.ink : Studio.cream)),
                selected: _instruments.contains(i),
                onSelected: (v) => setState(() => v ? _instruments.add(i) : _instruments.remove(i)),
              ),
          ]),
          const SectionTitle('Experience'),
          TextField(controller: _years, keyboardType: TextInputType.number, decoration: const InputDecoration(labelText: 'Years teaching')),
          const Gap(),
          TextField(controller: _qual, decoration: const InputDecoration(labelText: 'Qualifications')),
          const Gap(),
          TextField(controller: _id, decoration: const InputDecoration(labelText: 'Link to ID document')),
          const SectionTitle('Weekly availability'),
          Wrap(spacing: 8, children: [
            for (var d = 1; d <= 7; d++)
              FilterChip(
                label: Text(weekdayNames[d % 7], style: TextStyle(color: _days.contains(d % 7) ? Studio.ink : Studio.cream)),
                selected: _days.contains(d % 7),
                onSelected: (v) => setState(() => v ? _days.add(d % 7) : _days.remove(d % 7)),
              ),
          ]),
          const Gap(),
          Row(children: [
            Expanded(child: TextField(controller: _from, decoration: const InputDecoration(labelText: 'From (HH:MM)'))),
            const Gap(),
            Expanded(child: TextField(controller: _to, decoration: const InputDecoration(labelText: 'To (HH:MM)'))),
          ]),
          const SectionTitle('About you'),
          TextField(controller: _bio, maxLines: 4, decoration: const InputDecoration(hintText: 'A short bio students will see')),
          const Gap(24),
          FilledButton(onPressed: _busy ? null : _submit, child: Text(_busy ? 'Sending…' : 'Submit application')),
        ]),
      );
}

/// T-ApplyPending: submitted → documents checked → interview → admin approval.
class TeacherApplicationStatus extends StatelessWidget {
  const TeacherApplicationStatus({super.key});

  @override
  Widget build(BuildContext context) {
    final session = AppScope.of(context);
    return Scaffold(
      appBar: AppBar(actions: [TextButton(onPressed: session.logout, child: const Text('Sign out'))]),
      body: Loader<List<Application>>(
        load: () async => ((await context.api.get('/me/applications')) as List)
            .map((e) => Application.fromJson(e as Map<String, dynamic>))
            .where((a) => a.kind == 'teacher')
            .toList(),
        builder: (context, apps, reload) {
          final app = apps.isEmpty ? null : apps.last;
          final rejected = session.me?.user.status == 'rejected' || app?.status == 'declined';
          return PageList(children: [
            Text(rejected ? 'Application not approved' : 'Application in review', style: Studio.display(30)),
            const Gap(8),
            Text(
                rejected
                    ? 'Thanks for applying. The studio has decided not to go ahead this time.'
                    : 'The studio checks your documents, may invite you to a short interview, and then approves your account.',
                style: const TextStyle(color: Studio.text2)),
            const Gap(24),
            if (!rejected) ...[
              _Step('Submitted', done: true),
              _Step('Documents checked', done: app?.status == 'approved'),
              _Step('Interview', done: app?.status == 'approved'),
              _Step('Admin approval', done: app?.status == 'approved'),
            ],
            if (app?.status == 'action_needed') ...[
              const Gap(16),
              Callout('The studio asked: ${app!.infoRequest}'),
              const Gap(12),
              RespondToStudio(appId: app!.id, onSent: reload),
            ],
            const Gap(24),
            OutlinedButton(
              onPressed: () async {
                await session.refresh();
                await reload();
              },
              child: const Text('Check again'),
            ),
          ]);
        },
      ),
    );
  }
}

class _Step extends StatelessWidget {
  const _Step(this.label, {required this.done});
  final String label;
  final bool done;

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: Row(children: [
          Icon(done ? Icons.check_circle : Icons.radio_button_unchecked, color: done ? Studio.mint : Studio.dim),
          const Gap(),
          Text(label, style: TextStyle(color: done ? Studio.cream : Studio.muted, fontSize: 16)),
        ]),
      );
}

/// Answer the studio's request for more information (N-ActionNeeded / T-ApplyPending).
class RespondToStudio extends StatefulWidget {
  const RespondToStudio({super.key, required this.appId, required this.onSent});
  final int appId;
  final Future<void> Function() onSent;
  @override
  State<RespondToStudio> createState() => _RespondToStudioState();
}

class _RespondToStudioState extends State<RespondToStudio> {
  final _text = TextEditingController();

  @override
  Widget build(BuildContext context) => Column(children: [
        TextField(controller: _text, maxLines: 3, decoration: const InputDecoration(hintText: 'Your reply, or a link to the document')),
        const Gap(),
        FilledButton(
          onPressed: () async {
            final ok = await runAction(context, () => context.api.post('/me/applications/${widget.appId}/respond', {'response': _text.text}),
                success: 'Sent — the review continues');
            if (ok) await widget.onSent();
          },
          child: const Text('Send'),
        ),
      ]);
}

/// A withdrawn account.
class LeftStudioScreen extends StatelessWidget {
  const LeftStudioScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
              Text('You have left the studio', style: Studio.display(26)),
              const Gap(24),
              OutlinedButton(onPressed: AppScope.of(context).logout, child: const Text('Sign out')),
            ]),
          ),
        ),
      );
}
