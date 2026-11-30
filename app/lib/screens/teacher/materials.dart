import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../student/tasks.dart';

/// T-Materials: library of scores, exercises and assignments, with who each is shared with.
class MaterialsScreen extends StatelessWidget {
  const MaterialsScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Materials')),
        floatingActionButton: Builder(
          builder: (context) => FloatingActionButton.extended(
            backgroundColor: Studio.cream,
            foregroundColor: Studio.ink,
            onPressed: () => _add(context),
            icon: const Icon(Icons.add),
            label: const Text('Add'),
          ),
        ),
        body: Loader<(List<StudyMaterial>, List<StudentSummary>)>(
          load: () async {
            final api = context.api;
            final mats = ((await api.get('/materials')) as List).map((e) => StudyMaterial.fromJson(e as Map<String, dynamic>)).toList();
            final students = ((await api.get('/teacher/students')) as List).map((e) => StudentSummary.fromJson(e as Map<String, dynamic>)).toList();
            return (mats, students);
          },
          builder: (context, data, reload) {
            final (mats, students) = data;
            final names = {for (final s in students) s.user.id: s.user.firstName};
            return PageList(children: [
              if (mats.isEmpty) const Empty('Add scores, exercises and links to share with students.'),
              for (final m in mats) ...[
                MaterialTile(
                  material: m,
                  trailing: TextButton(
                    onPressed: () async {
                      await _share(context, m, students);
                      await reload();
                    },
                    child: const Text('Share'),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.only(left: 12, top: 4, bottom: 12),
                  child: Text(
                    m.sharedWith.isEmpty ? 'Not shared' : 'Shared with ${m.sharedWith.map((id) => names[id] ?? '#$id').join(', ')}',
                    style: const TextStyle(color: Studio.muted, fontSize: 12),
                  ),
                ),
              ],
            ]);
          },
        ),
      );

  static Future<void> _add(BuildContext context) async {
    final title = TextEditingController();
    final url = TextEditingController();
    var kind = 'score';
    final ok = await showModalBottomSheet<bool>(
      context: context,
      isScrollControlled: true,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => Padding(
          padding: EdgeInsets.fromLTRB(20, 20, 20, 20 + MediaQuery.of(c).viewInsets.bottom),
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('New material', style: Studio.display(22)),
            const Gap(16),
            TextField(controller: title, decoration: const InputDecoration(labelText: 'Title')),
            const Gap(),
            TextField(controller: url, keyboardType: TextInputType.url, decoration: const InputDecoration(labelText: 'Link (PDF, video, drive)')),
            const Gap(),
            Wrap(spacing: 8, children: [
              for (final k in ['score', 'exercise', 'assignment', 'link'])
                ChoiceChip(
                  label: Text(k, style: TextStyle(color: kind == k ? Studio.ink : Studio.cream)),
                  selected: kind == k,
                  onSelected: (_) => set(() => kind = k),
                ),
            ]),
            const Gap(20),
            FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Add')),
          ]),
        ),
      ),
    );
    if (ok == true && context.mounted) {
      await runAction(context, () => context.api.post('/teacher/materials', {'title': title.text, 'url': url.text, 'kind': kind}),
          success: 'Added — pull to refresh');
    }
  }

  static Future<void> _share(BuildContext context, StudyMaterial m, List<StudentSummary> students) async {
    final picked = <int>{};
    final ok = await showModalBottomSheet<bool>(
      context: context,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => SafeArea(
          child: ListView(shrinkWrap: true, padding: const EdgeInsets.all(20), children: [
            Text('Share "${m.title}"', style: Studio.display(20)),
            const Gap(),
            for (final s in students)
              CheckboxListTile(
                value: picked.contains(s.user.id) || m.sharedWith.contains(s.user.id),
                onChanged: m.sharedWith.contains(s.user.id) ? null : (v) => set(() => v == true ? picked.add(s.user.id) : picked.remove(s.user.id)),
                title: Text(s.user.name),
              ),
            const Gap(),
            FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Share')),
          ]),
        ),
      ),
    );
    if (ok == true && picked.isNotEmpty && context.mounted) {
      await runAction(context, () => context.api.post('/teacher/materials/${m.id}/share', {'student_ids': picked.toList()}), success: 'Shared');
    }
  }
}
