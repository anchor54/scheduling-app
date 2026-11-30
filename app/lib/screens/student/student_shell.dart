import 'package:flutter/material.dart';

import '../../widgets/common.dart';
import 'history.dart';
import 'home.dart';
import 'schedule.dart';
import 'tasks.dart';

/// Student dock: Home, Schedule, Tasks, History.
class StudentShell extends StatelessWidget {
  const StudentShell({super.key});

  @override
  Widget build(BuildContext context) => const DockShell(
        items: [
          DockItem(Icons.home_rounded, 'Home'),
          DockItem(Icons.calendar_month_rounded, 'Schedule'),
          DockItem(Icons.music_note_rounded, 'Tasks'),
          DockItem(Icons.history_rounded, 'History'),
        ],
        pages: [StudentHomeScreen(), ScheduleScreen(), TasksScreen(), HistoryScreen()],
      );
}
