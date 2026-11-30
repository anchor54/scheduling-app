import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';

/// S-Tasks: practice tasks from the teacher, plus shared study materials.
class TasksScreen extends StatelessWidget {
  const TasksScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<(List<Task>, List<StudyMaterial>)>(
            load: () async {
              final api = context.api;
              final tasks = ((await api.get('/tasks')) as List).map((e) => Task.fromJson(e as Map<String, dynamic>)).toList();
              final mats = ((await api.get('/materials')) as List).map((e) => StudyMaterial.fromJson(e as Map<String, dynamic>)).toList();
              return (tasks, mats);
            },
            builder: (context, data, reload) {
              final (tasks, mats) = data;
              final open = tasks.where((t) => !t.done).toList();
              final done = tasks.where((t) => t.done).toList();
              return PageList(children: [
                Text('Practice', style: Studio.display(30)),
                const Gap(16),
                if (tasks.isEmpty) const Empty('Your teacher hasn\'t set any tasks yet.'),
                for (final t in [...open, ...done]) ...[
                  TaskTile(
                    task: t,
                    material: findMaterial(mats, t.materialId),
                    onToggle: (v) async {
                      await runAction(context, () => context.api.patch('/student/tasks/${t.id}', {'done': v}));
                      await reload();
                    },
                  ),
                  const Gap(8),
                ],
                const SectionTitle('Study materials'),
                if (mats.isEmpty) const Empty('Nothing shared yet.'),
                for (final m in mats) ...[MaterialTile(material: m), const Gap(8)],
              ]);
            },
          ),
        ),
      );
}

StudyMaterial? findMaterial(List<StudyMaterial> mats, int? id) {
  for (final m in mats) {
    if (m.id == id) return m;
  }
  return null;
}

class TaskTile extends StatelessWidget {
  const TaskTile({super.key, required this.task, this.material, this.onToggle});
  final Task task;
  final StudyMaterial? material;
  final ValueChanged<bool>? onToggle;

  @override
  Widget build(BuildContext context) => Panel(
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Checkbox(value: task.done, onChanged: onToggle == null ? null : (v) => onToggle!(v ?? false)),
          const Gap(4),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Gap(10),
              Text(task.title,
                  style: TextStyle(
                    fontWeight: FontWeight.w600,
                    decoration: task.done ? TextDecoration.lineThrough : null,
                    color: task.done ? Studio.muted : Studio.cream,
                  )),
              if (task.details.isNotEmpty) Text(task.details, style: const TextStyle(color: Studio.text2)),
              if (task.dueDate.isNotEmpty) Text('Due ${task.dueDate}', style: const TextStyle(color: Studio.muted, fontSize: 12)),
              if (material != null) ...[const Gap(6), Tag(material!.title, color: Studio.lavender, textColor: Studio.ink)],
            ]),
          ),
        ]),
      );
}

class MaterialTile extends StatelessWidget {
  const MaterialTile({super.key, required this.material, this.trailing});
  final StudyMaterial material;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => Panel(
        onTap: () async {
          await Clipboard.setData(ClipboardData(text: material.url));
          if (context.mounted) {
            ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Link copied')));
          }
        },
        child: Row(children: [
          Icon(
            switch (material.kind) {
              'score' => Icons.library_music_outlined,
              'exercise' => Icons.fitness_center,
              'assignment' => Icons.assignment_outlined,
              _ => Icons.link,
            },
            color: Studio.lavender,
          ),
          const Gap(),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(material.title, style: const TextStyle(fontWeight: FontWeight.w600)),
              Text(material.url, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Studio.muted, fontSize: 12)),
            ]),
          ),
          trailing ?? const Icon(Icons.copy, size: 18, color: Studio.muted),
        ]),
      );
}
