import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../student/notifications.dart';
import 'enrollment.dart';

/// N-Instrument (step 1 of 4).
class InstrumentScreen extends StatelessWidget {
  const InstrumentScreen({super.key});

  static const _colors = [Studio.lavender, Studio.coral, Studio.mint, Studio.lavender, Studio.coral];

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Step 1 of 4')),
        body: Loader<List<Map<String, dynamic>>>(
          load: () async => ((await context.api.get('/instruments')) as List).cast<Map<String, dynamic>>(),
          builder: (context, list, _) => PageList(bottomPadding: 40, children: [
            Text('What would you like to learn?', style: Studio.display(28)),
            const Gap(20),
            for (var i = 0; i < list.length; i++) ...[
              _InstrumentTile(name: list[i]['name'] as String, teachers: list[i]['teachers'] as int, color: _colors[i % _colors.length]),
              const Gap(),
            ],
          ]),
        ),
      );
}

class _InstrumentTile extends StatelessWidget {
  const _InstrumentTile({required this.name, required this.teachers, required this.color});
  final String name;
  final int teachers;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final available = teachers > 0;
    return Panel(
      color: available ? color : Studio.card,
      padding: const EdgeInsets.all(20),
      onTap: () {
        if (available) {
          Navigator.push(context, MaterialPageRoute(builder: (_) => TeachersScreen(instrument: name)));
        } else {
          _waitlist(context);
        }
      },
      child: Row(children: [
        Expanded(child: Text(name, style: Studio.display(22, color: available ? Studio.ink : Studio.cream))),
        Text(available ? '$teachers teacher${teachers == 1 ? '' : 's'}' : 'Join waitlist',
            style: TextStyle(color: available ? Studio.ink : Studio.coralText, fontWeight: FontWeight.w600)),
      ]),
    );
  }

  Future<void> _waitlist(BuildContext context) async {
    if (AppScope.read(context).me == null) {
      ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('No $name teacher yet. Create an account from a trial booking to join the waitlist.')));
      return;
    }
    await runAction(context, () => context.api.post('/waitlist', {'instrument': name}), success: "You're on the $name waitlist");
  }
}

/// N-Teachers (step 2): teachers for that instrument with their next free slot.
class TeachersScreen extends StatefulWidget {
  const TeachersScreen({super.key, required this.instrument});
  final String instrument;
  @override
  State<TeachersScreen> createState() => _TeachersScreenState();
}

class _TeachersScreenState extends State<TeachersScreen> {
  String? _style;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Step 2 of 4')),
        body: Loader<List<TeacherCard>>(
          load: () async => ((await context.api.get('/teachers', {'instrument': widget.instrument})) as List)
              .map((e) => TeacherCard.fromJson(e as Map<String, dynamic>))
              .toList(),
          builder: (context, all, _) {
            final styles = {for (final t in all) ...t.profile.styles}.toList()..sort();
            final shown = _style == null ? all : all.where((t) => t.profile.styles.contains(_style)).toList();
            return PageList(bottomPadding: 40, children: [
              Text('${widget.instrument} teachers', style: Studio.display(28)),
              const Gap(16),
              if (styles.isNotEmpty)
                Wrap(spacing: 8, children: [
                  ChoiceChip(
                    label: Text('All', style: TextStyle(color: _style == null ? Studio.ink : Studio.cream)),
                    selected: _style == null,
                    onSelected: (_) => setState(() => _style = null),
                  ),
                  for (final s in styles)
                    ChoiceChip(
                      label: Text(s, style: TextStyle(color: _style == s ? Studio.ink : Studio.cream)),
                      selected: _style == s,
                      onSelected: (_) => setState(() => _style = s),
                    ),
                ]),
              const Gap(16),
              if (shown.isEmpty) const Empty('No teachers match.'),
              for (final t in shown) ...[
                Panel(
                  padding: const EdgeInsets.all(18),
                  onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => TeacherProfileScreen(teacher: t))),
                  child: Row(children: [
                    CircleAvatar(
                      radius: 26,
                      backgroundColor: Studio.lavender,
                      child: Text(t.name[0], style: Studio.display(22, color: Studio.ink)),
                    ),
                    const Gap(14),
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Text(t.name, style: Studio.display(18, weight: FontWeight.w600)),
                        Text('${t.profile.yearsTeaching} yrs · ${t.profile.styles.join(', ')}', style: const TextStyle(color: Studio.muted)),
                        const Gap(6),
                        Text(t.nextFree == null ? 'No open times yet' : 'Next free: ${fmtDayTime(t.nextFree!)}',
                            style: const TextStyle(color: Studio.mint, fontSize: 13)),
                      ]),
                    ),
                    const Icon(Icons.chevron_right, color: Studio.muted),
                  ]),
                ),
                const Gap(),
              ],
            ]);
          },
        ),
      );
}

/// N-Profile: bio, years teaching, lesson length, what happens in the trial.
class TeacherProfileScreen extends StatelessWidget {
  const TeacherProfileScreen({super.key, required this.teacher});
  final TeacherCard teacher;

  @override
  Widget build(BuildContext context) {
    final p = teacher.profile;
    return Scaffold(
      appBar: AppBar(),
      body: PageList(children: [
        CircleAvatar(radius: 40, backgroundColor: Studio.lavender, child: Text(teacher.name[0], style: Studio.display(34, color: Studio.ink))),
        const Gap(16),
        Text(teacher.name, style: Studio.display(30)),
        Text(p.instruments.join(' · '), style: const TextStyle(color: Studio.muted)),
        const Gap(20),
        Row(children: [
          _Stat('${p.yearsTeaching}', 'years teaching'),
          const Gap(),
          _Stat('${p.lessonMinutes}', 'min lessons'),
        ]),
        const SectionTitle('About'),
        Text(p.bio.isEmpty ? 'No bio yet.' : p.bio, style: const TextStyle(color: Studio.text2, height: 1.5)),
        if (p.qualifications.isNotEmpty) ...[
          const Gap(8),
          Text(p.qualifications, style: const TextStyle(color: Studio.muted)),
        ],
        const SectionTitle('Your trial'),
        const Text(
            "A 45-minute one-to-one lesson. You'll play a little, talk about what you want to learn, and leave with something to practise. "
            'Nothing is charged until the teacher confirms.',
            style: TextStyle(color: Studio.text2, height: 1.5)),
      ]),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(20),
          child: FilledButton(
            onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => TrialTimeScreen(teacher: teacher))),
            child: const Text('Choose a trial time'),
          ),
        ),
      ),
    );
  }
}

class _Stat extends StatelessWidget {
  const _Stat(this.value, this.label);
  final String value, label;
  @override
  Widget build(BuildContext context) => Expanded(
        child: Panel(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(value, style: Studio.display(30, weight: FontWeight.w800)),
            Text(label, style: const TextStyle(color: Studio.muted)),
          ]),
        ),
      );
}

/// N-Availability (step 3): pick a day and time from the teacher's open slots.
class TrialTimeScreen extends StatefulWidget {
  const TrialTimeScreen({super.key, required this.teacher});
  final TeacherCard teacher;
  @override
  State<TrialTimeScreen> createState() => _TrialTimeScreenState();
}

class _TrialTimeScreenState extends State<TrialTimeScreen> {
  Slot? _slot;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Step 3 of 4')),
        body: Loader<List<Slot>>(
          load: () async => ((await context.api.get('/teachers/${widget.teacher.id}/slots')) as List)
              .map((e) => Slot.fromJson(e as Map<String, dynamic>))
              .toList(),
          builder: (context, slots, _) => PageList(children: [
            Text('Pick a trial time with ${widget.teacher.name.split(' ').first}', style: Studio.display(26)),
            const Gap(20),
            SlotPicker(slots: slots, selected: _slot, onChanged: (s) => setState(() => _slot = s)),
          ]),
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(
              onPressed: _slot == null
                  ? null
                  : () => Navigator.push(context, MaterialPageRoute(builder: (_) => TrialConfirmScreen(teacher: widget.teacher, slot: _slot!))),
              child: const Text('Continue'),
            ),
          ),
        ),
      );
}

/// N-Confirm (step 4): review the trial and enter student details. "I'm booking for my child" adds guardian fields.
class TrialConfirmScreen extends StatefulWidget {
  const TrialConfirmScreen({super.key, required this.teacher, required this.slot});
  final TeacherCard teacher;
  final Slot slot;
  @override
  State<TrialConfirmScreen> createState() => _TrialConfirmScreenState();
}

class _TrialConfirmScreenState extends State<TrialConfirmScreen> {
  final _name = TextEditingController();
  final _phone = TextEditingController();
  final _email = TextEditingController();
  final _password = TextEditingController();
  final _experience = TextEditingController();
  final _gName = TextEditingController();
  final _gPhone = TextEditingController();
  final _gEmail = TextEditingController();
  bool _child = false;
  bool _busy = false;

  Future<void> _book() async {
    final session = AppScope.read(context);
    setState(() => _busy = true);
    final ok = await runAction(context, () async {
      if (session.me == null) {
        await session.register({
          'role': 'student',
          'name': _name.text,
          'phone': _phone.text,
          'email': _email.text,
          'password': _password.text,
          'instrument': widget.teacher.profile.instruments.isEmpty ? '' : widget.teacher.profile.instruments.first,
          'experience': _experience.text,
          if (_child) ...{'guardian_name': _gName.text, 'guardian_phone': _gPhone.text, 'guardian_email': _gEmail.text},
        });
      }
      await session.api.post('/student/bookings/demo', {'slot_id': widget.slot.id});
    });
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) {
      Navigator.pushAndRemoveUntil(
        context,
        MaterialPageRoute(builder: (_) => TrialBookedScreen(teacher: widget.teacher, slot: widget.slot)),
        (r) => r.isFirst,
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final signedIn = AppScope.of(context).me != null;
    return Scaffold(
      appBar: AppBar(title: const Text('Step 4 of 4')),
      body: ListView(padding: const EdgeInsets.fromLTRB(20, 8, 20, 40), children: [
        Text('Confirm your trial', style: Studio.display(28)),
        const Gap(16),
        Panel(
          color: Studio.mint,
          padding: const EdgeInsets.all(20),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(fmtDay(widget.slot.startsAt), style: Studio.display(22, color: Studio.ink)),
            Text('${fmtTime(widget.slot.startsAt)} · 45 min with ${widget.teacher.name}', style: const TextStyle(color: Studio.ink)),
          ]),
        ),
        if (!signedIn) ...[
          const SectionTitle('Student'),
          TextField(controller: _name, decoration: const InputDecoration(labelText: "Student's name")),
          const Gap(),
          TextField(controller: _phone, keyboardType: TextInputType.phone, decoration: const InputDecoration(labelText: 'Phone')),
          const Gap(),
          TextField(controller: _email, keyboardType: TextInputType.emailAddress, decoration: const InputDecoration(labelText: 'Email')),
          const Gap(),
          TextField(controller: _password, obscureText: true, decoration: const InputDecoration(labelText: 'Create a password (8+ characters)')),
          const Gap(),
          TextField(controller: _experience, decoration: const InputDecoration(labelText: 'Experience (e.g. complete beginner)')),
          const Gap(8),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text("I'm booking for my child"),
            value: _child,
            onChanged: (v) => setState(() => _child = v),
          ),
          if (_child) ...[
            TextField(controller: _gName, decoration: const InputDecoration(labelText: 'Guardian name')),
            const Gap(),
            TextField(controller: _gPhone, keyboardType: TextInputType.phone, decoration: const InputDecoration(labelText: 'Guardian phone')),
            const Gap(),
            TextField(controller: _gEmail, keyboardType: TextInputType.emailAddress, decoration: const InputDecoration(labelText: 'Guardian email')),
          ],
        ],
        const Gap(24),
        FilledButton(onPressed: _busy ? null : _book, child: Text(_busy ? 'Booking…' : 'Request trial')),
        const Gap(8),
        const Text('Nothing is charged until the teacher confirms.', textAlign: TextAlign.center, style: TextStyle(color: Studio.muted)),
      ]),
    );
  }
}

/// N-Booked: "Awaiting Meera's reply".
class TrialBookedScreen extends StatelessWidget {
  const TrialBookedScreen({super.key, required this.teacher, required this.slot});
  final TeacherCard teacher;
  final Slot slot;

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Spacer(),
              const Icon(Icons.hourglass_top_rounded, size: 48, color: Studio.mint),
              const Gap(16),
              Text("Awaiting ${teacher.name.split(' ').first}'s reply", style: Studio.display(30)),
              const Gap(8),
              Text('${fmtDayTime(slot.startsAt)}. Your teacher confirms or suggests another time. The trial fee is due once confirmed.',
                  style: const TextStyle(color: Studio.text2, height: 1.5)),
              const Spacer(),
              FilledButton(onPressed: () => Navigator.of(context).popUntil((r) => r.isFirst), child: const Text('Done')),
            ]),
          ),
        ),
      );
}

/// Home for a new student: their trials, booking another, and applying to enrol.
class NewStudentHome extends StatelessWidget {
  const NewStudentHome({super.key});

  @override
  Widget build(BuildContext context) {
    final session = AppScope.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text('Hi ${session.me!.user.firstName}'),
        actions: [
          IconButton(
            icon: const Icon(Icons.notifications_none),
            onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const NotificationsScreen())),
          ),
          TextButton(onPressed: session.logout, child: const Text('Sign out')),
        ],
      ),
      body: Loader<List<Booking>>(
        load: () async {
          final from = DateTime.now().subtract(const Duration(days: 90));
          final res = await context.api.get('/bookings', {'from': fmtYmd(from), 'to': fmtYmd(DateTime.now().add(const Duration(days: 90)))});
          return (res as List).map((e) => Booking.fromJson(e as Map<String, dynamic>)).toList();
        },
        builder: (context, trials, reload) {
          final tookOne = trials.any((b) => b.status == 'attended' || (b.status == 'confirmed' && !b.upcoming));
          return PageList(children: [
            Text('Your trials', style: Studio.display(28)),
            const Gap(16),
            if (trials.isEmpty) const Empty('No trials yet.'),
            for (final b in trials) ...[ClassCard(booking: b), const Gap()],
            const Gap(8),
            OutlinedButton(
              onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const InstrumentScreen())),
              child: const Text('Book a trial'),
            ),
            const SectionTitle('Ready to join?'),
            Text(
                tookOne
                    ? 'Pick your teacher, regular times and classes per month. The studio approves enrolments.'
                    : 'After your trial you can apply to enrol with that teacher.',
                style: const TextStyle(color: Studio.text2)),
            const Gap(12),
            FilledButton(
              onPressed: tookOne ? () => Navigator.push(context, MaterialPageRoute(builder: (_) => const EnrollScreen())) : null,
              child: const Text('Apply to enrol'),
            ),
          ]);
        },
      ),
    );
  }
}
