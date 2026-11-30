import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import 'book.dart';
import 'notifications.dart';
import 'profile.dart';
import 'session_screen.dart';

/// S-Home (and S-Paused when the fee is overdue).
class StudentHomeScreen extends StatelessWidget {
  const StudentHomeScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<StudentHome>(
            load: () async => StudentHome.fromJson(await context.api.get('/student/home') as Map<String, dynamic>),
            builder: (context, h, reload) => PageList(children: [
              Row(children: [
                Expanded(child: Text('Hi ${h.name.split(' ').first}', style: Studio.display(30))),
                IconButton(
                  icon: Badge(isLabelVisible: h.unread > 0, label: Text('${h.unread}'), child: const Icon(Icons.notifications_none)),
                  onPressed: () async {
                    await Navigator.push(context, MaterialPageRoute(builder: (_) => const NotificationsScreen()));
                    await reload();
                  },
                ),
                IconButton(
                  icon: const Icon(Icons.person_outline),
                  onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const ProfileScreen())),
                ),
              ]),
              const Gap(16),
              if (h.paused) ...[
                Callout(
                  'Your account is paused until the fee is paid. Nothing can be booked meanwhile.',
                  action: TextButton(
                    onPressed: () async {
                      await Navigator.push(context, MaterialPageRoute(builder: (_) => const InvoicesScreen()));
                      await reload();
                    },
                    child: const Text('Pay now', style: TextStyle(color: Studio.coralText, fontWeight: FontWeight.w700)),
                  ),
                ),
                const Gap(16),
              ] else if (h.unpaid.isNotEmpty) ...[
                Callout(
                  '${h.unpaid.length} fee${h.unpaid.length == 1 ? '' : 's'} due — ${h.unpaid.first.description}',
                  action: TextButton(
                    onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const InvoicesScreen())),
                    child: const Text('View', style: TextStyle(color: Studio.coralText)),
                  ),
                ),
                const Gap(16),
              ],
              BudgetMeter(used: h.budget.used, total: h.budget.total),
              const SectionTitle('Next class'),
              if (h.nextClass == null)
                const Empty('Nothing booked yet.')
              else
                ClassCard(
                  booking: h.nextClass!,
                  big: true,
                  onTap: () async {
                    await Navigator.push(context, MaterialPageRoute(builder: (_) => SessionScreen(bookingId: h.nextClass!.id)));
                    await reload();
                  },
                ),
              const Gap(16),
              Row(children: [
                Expanded(
                  child: _Shortcut(
                    color: Studio.coral,
                    icon: Icons.replay_rounded,
                    label: 'Make up a class',
                    onTap: h.paused ? null : () => _open(context, const MakeupMissedScreen(), reload),
                  ),
                ),
                const Gap(),
                Expanded(
                  child: _Shortcut(
                    color: Studio.mint,
                    icon: Icons.person_search_rounded,
                    label: 'Try a teacher',
                    onTap: h.paused ? null : () => _open(context, const DemoTeacherScreen(), reload),
                  ),
                ),
              ]),
              const Gap(12),
              FilledButton.icon(
                onPressed: h.paused ? null : () => _open(context, const BookScreen(), reload),
                icon: const Icon(Icons.add),
                label: const Text('Book a class'),
              ),
              const SectionTitle("This week's practice"),
              if (h.tasks.isEmpty) const Empty('No practice tasks right now.'),
              for (final t in h.tasks.take(3)) ...[
                Panel(
                  child: Row(children: [
                    const Icon(Icons.music_note, color: Studio.lavender),
                    const Gap(),
                    Expanded(child: Text(t.title)),
                    if (t.dueDate.isNotEmpty) Text('Due ${t.dueDate.substring(5)}', style: const TextStyle(color: Studio.muted, fontSize: 12)),
                  ]),
                ),
                const Gap(8),
              ],
            ]),
          ),
        ),
      );

  static Future<void> _open(BuildContext context, Widget page, Future<void> Function() reload) async {
    await Navigator.push(context, MaterialPageRoute(builder: (_) => page));
    await reload();
  }
}

class _Shortcut extends StatelessWidget {
  const _Shortcut({required this.color, required this.icon, required this.label, this.onTap});
  final Color color;
  final IconData icon;
  final String label;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => Opacity(
        opacity: onTap == null ? 0.4 : 1,
        child: Panel(
          color: color,
          padding: const EdgeInsets.all(18),
          onTap: onTap,
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Icon(icon, color: Studio.ink),
            const Gap(24),
            Text(label, style: Studio.display(17, color: Studio.ink, weight: FontWeight.w600)),
          ]),
        ),
      );
}
