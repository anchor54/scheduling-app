import 'package:flutter/material.dart';

import 'api/client.dart';
import 'screens/admin/admin_shell.dart';
import 'screens/auth/welcome.dart';
import 'screens/onboarding/enrollment.dart';
import 'screens/onboarding/instrument.dart';
import 'screens/student/student_shell.dart';
import 'screens/teacher/teacher_shell.dart';
import 'state/session.dart';
import 'theme.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  final session = Session(Api())..restore();
  runApp(StudioApp(session: session));
}

class StudioApp extends StatelessWidget {
  const StudioApp({super.key, required this.session});
  final Session session;

  @override
  Widget build(BuildContext context) => AppScope(
        session: session,
        child: MaterialApp(
          title: 'Studio',
          debugShowCheckedModeBanner: false,
          theme: Studio.theme(),
          home: const RoleHome(),
        ),
      );
}

/// Picks the home screen from who is signed in and where their account stands.
class RoleHome extends StatelessWidget {
  const RoleHome({super.key});

  @override
  Widget build(BuildContext context) {
    final session = AppScope.of(context);
    if (session.loading) {
      return const Scaffold(body: Center(child: CircularProgressIndicator(color: Studio.cream)));
    }
    final me = session.me;
    if (me == null) return const WelcomeScreen();
    switch (me.user.role) {
      case 'admin':
        return const AdminShell();
      case 'teacher':
        return me.user.status == 'active' ? const TeacherShell() : const TeacherApplicationStatus();
      default:
        switch (me.user.status) {
          case 'prospect':
            return const NewStudentHome();
          case 'pending':
            return const EnrollmentPendingScreen();
          case 'active':
          case 'paused':
            return const StudentShell();
        }
        return const LeftStudioScreen();
    }
  }
}
