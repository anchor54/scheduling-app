import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import 'book.dart';

/// S-History: past sessions with attended / missed / cancelled counts; a missed class links to "Book make-up".
class HistoryScreen extends StatelessWidget {
  const HistoryScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<Map<String, dynamic>>(
            load: () async => await context.api.get('/student/history') as Map<String, dynamic>,
            builder: (context, h, reload) {
              final sessions = (h['sessions'] as List).map((e) => Booking.fromJson(e as Map<String, dynamic>)).toList();
              final makeupable = (h['makeupable'] as List).map((e) => (e as num).toInt()).toSet();
              return PageList(children: [
                Text('History', style: Studio.display(30)),
                const Gap(16),
                Row(children: [
                  _Count('${h['attended']}', 'attended', Studio.mint),
                  const Gap(8),
                  _Count('${h['missed']}', 'missed', Studio.coral),
                  const Gap(8),
                  _Count('${h['cancelled']}', 'cancelled', Studio.raised),
                ]),
                const Gap(16),
                if (sessions.isEmpty) const Empty('No past classes yet.'),
                for (final b in sessions) ...[
                  Panel(
                    child: Row(children: [
                      Container(width: 6, height: 40, decoration: BoxDecoration(color: kindColor(b.kind), borderRadius: BorderRadius.circular(3))),
                      const Gap(),
                      Expanded(
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          Text(fmtDayTime(b.startsAt), style: const TextStyle(fontWeight: FontWeight.w600)),
                          Text('${kindLabel(b.kind)} · ${b.teacherName}', style: const TextStyle(color: Studio.muted)),
                        ]),
                      ),
                      if (makeupable.contains(b.id))
                        TextButton(
                          onPressed: () async {
                            await Navigator.push(context, MaterialPageRoute(builder: (_) => MakeupPickScreen(missed: b)));
                            await reload();
                          },
                          child: const Text('Book make-up', style: TextStyle(color: Studio.coralText)),
                        )
                      else
                        Tag.status(b.status == 'confirmed' ? 'attended' : b.status),
                    ]),
                  ),
                  const Gap(8),
                ],
              ]);
            },
          ),
        ),
      );
}

class _Count extends StatelessWidget {
  const _Count(this.value, this.label, this.color);
  final String value, label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final onLight = color != Studio.raised;
    return Expanded(
      child: Panel(
        color: color,
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(value, style: Studio.display(30, weight: FontWeight.w800, color: onLight ? Studio.ink : Studio.cream)),
          Text(label, style: TextStyle(color: onLight ? Studio.ink : Studio.muted)),
        ]),
      ),
    );
  }
}
