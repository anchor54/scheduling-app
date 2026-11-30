import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';

/// N-/S-Notifications: reminders, request outcomes, missed-class notices.
class NotificationsScreen extends StatelessWidget {
  const NotificationsScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Notifications')),
        body: Loader<List<Notice>>(
          load: () async => ((await context.api.get('/notifications')) as List).map((e) => Notice.fromJson(e as Map<String, dynamic>)).toList(),
          builder: (context, list, reload) => PageList(bottomPadding: 40, children: [
            if (list.isEmpty) const Empty('All caught up.'),
            for (final n in list) ...[
              Panel(
                color: n.read ? Studio.card : Studio.raised,
                onTap: n.read
                    ? null
                    : () async {
                        await context.api.post('/notifications/${n.id}/read');
                        await reload();
                      },
                child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Container(
                    margin: const EdgeInsets.only(top: 6),
                    width: 8,
                    height: 8,
                    decoration: BoxDecoration(shape: BoxShape.circle, color: n.read ? Colors.transparent : Studio.coral),
                  ),
                  const Gap(),
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(n.title, style: const TextStyle(fontWeight: FontWeight.w700)),
                      if (n.body.isNotEmpty) Text(n.body, style: const TextStyle(color: Studio.text2)),
                      const Gap(4),
                      Text(fmtDayTime(n.createdAt), style: const TextStyle(color: Studio.dim, fontSize: 12)),
                    ]),
                  ),
                ]),
              ),
              const Gap(8),
            ],
          ]),
        ),
      );
}
