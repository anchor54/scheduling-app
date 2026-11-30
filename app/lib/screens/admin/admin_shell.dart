import 'package:flutter/material.dart';

import '../../widgets/common.dart';
import 'approvals.dart';
import 'overview.dart';
import 'people.dart';
import 'settings.dart';

/// Admin dock: Overview, Approvals, People, Settings.
class AdminShell extends StatelessWidget {
  const AdminShell({super.key});

  @override
  Widget build(BuildContext context) => const DockShell(
        items: [
          DockItem(Icons.dashboard_rounded, 'Overview'),
          DockItem(Icons.fact_check_rounded, 'Approvals'),
          DockItem(Icons.people_alt_rounded, 'People'),
          DockItem(Icons.tune_rounded, 'Settings'),
        ],
        pages: [OverviewScreen(), ApprovalsScreen(), PeopleScreen(), SettingsScreen()],
      );
}
