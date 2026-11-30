import 'package:flutter/material.dart';

import '../../widgets/common.dart';
import 'calendar.dart';
import 'requests.dart';
import 'students.dart';
import 'today.dart';

/// Teacher dock: Today, Students, Requests, Calendar.
class TeacherShell extends StatelessWidget {
  const TeacherShell({super.key});

  @override
  Widget build(BuildContext context) => const DockShell(
        items: [
          DockItem(Icons.today_rounded, 'Today'),
          DockItem(Icons.people_alt_rounded, 'Students'),
          DockItem(Icons.inbox_rounded, 'Requests'),
          DockItem(Icons.calendar_month_rounded, 'Calendar'),
        ],
        pages: [TodayScreen(), StudentsScreen(), TeacherRequestsScreen(), CalendarScreen()],
      );
}
