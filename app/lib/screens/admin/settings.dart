import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';

/// Studio defaults: seats per slot (F1-T-Seats), monthly change limit, default classes per month, fees.
class SettingsScreen extends StatelessWidget {
  const SettingsScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<Settings>(
            load: () async => Settings.fromJson(await context.api.get('/admin/settings') as Map<String, dynamic>),
            builder: (context, s, reload) => _SettingsForm(settings: s, onSaved: reload),
          ),
        ),
      );
}

class _SettingsForm extends StatefulWidget {
  const _SettingsForm({required this.settings, required this.onSaved});
  final Settings settings;
  final Future<void> Function() onSaved;
  @override
  State<_SettingsForm> createState() => _SettingsFormState();
}

class _SettingsFormState extends State<_SettingsForm> {
  late final Settings s = widget.settings;

  Widget _stepper(String label, String help, int value, ValueChanged<int> set, {int min = 0, int max = 31}) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: Panel(
          child: Row(children: [
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(label, style: const TextStyle(fontWeight: FontWeight.w700)),
                Text(help, style: const TextStyle(color: Studio.muted, fontSize: 12)),
              ]),
            ),
            IconButton(onPressed: value > min ? () => setState(() => set(value - 1)) : null, icon: const Icon(Icons.remove)),
            SizedBox(width: 36, child: Text('$value', textAlign: TextAlign.center, style: Studio.display(22))),
            IconButton(onPressed: value < max ? () => setState(() => set(value + 1)) : null, icon: const Icon(Icons.add)),
          ]),
        ),
      );

  @override
  Widget build(BuildContext context) => PageList(children: [
        Text('Settings', style: Studio.display(30)),
        const Gap(16),
        _stepper('Seats per slot', 'Applies to every slot teachers publish', s.seatsPerSlot, (v) => s.seatsPerSlot = v, min: 1, max: 20),
        _stepper('Changes per month', 'Moves or cancels before the studio must approve', s.changeLimit, (v) => s.changeLimit = v),
        _stepper('Default classes per month', 'For newly enrolled students', s.defaultBudget, (v) => s.defaultBudget = v),
        _stepper('Cancellation notice (hours)', 'Later cancels still count', s.cancelNoticeHours, (v) => s.cancelNoticeHours = v, max: 72),
        _stepper('Trial fee (₹100s)', 'Charged once the teacher confirms', s.trialFee ~/ 10000, (v) => s.trialFee = v * 10000, max: 100),
        _stepper('Extra class fee (₹100s)', 'For classes beyond the monthly limit', s.extraClassFee ~/ 10000, (v) => s.extraClassFee = v * 10000, max: 100),
        const Gap(8),
        FilledButton(
          onPressed: () async {
            await runAction(context, () => context.api.put('/admin/settings', s.toJson()), success: 'Saved');
            await widget.onSaved();
          },
          child: const Text('Save'),
        ),
        const Gap(24),
        OutlinedButton(onPressed: AppScope.read(context).logout, child: const Text('Sign out')),
      ]);
}
