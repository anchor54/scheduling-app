import 'package:flutter/widgets.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../api/client.dart';
import '../api/models.dart';

/// Who is signed in. Persists the token and decides which home the app shows.
class Session extends ChangeNotifier {
  Session(this.api);

  final Api api;
  Me? me;
  bool loading = true;

  static const _tokenKey = 'token';

  Future<void> restore() async {
    final prefs = await SharedPreferences.getInstance();
    api.token = prefs.getString(_tokenKey);
    if (api.token != null) {
      try {
        await refresh();
      } on ApiException catch (e) {
        if (e.status == 401) await _clear();
      }
    }
    loading = false;
    notifyListeners();
  }

  Future<void> refresh() async {
    me = Me.fromJson(await api.get('/me') as Map<String, dynamic>);
    notifyListeners();
  }

  Future<void> login(String login, String password) async {
    final res = await api.post('/auth/login', {'login': login, 'password': password}) as Map<String, dynamic>;
    await _signedIn(res);
  }

  Future<void> register(Map<String, dynamic> body) async {
    final res = await api.post('/auth/register', body) as Map<String, dynamic>;
    await _signedIn(res);
  }

  Future<void> _signedIn(Map<String, dynamic> res) async {
    api.token = res['token'] as String;
    me = Me.fromJson(res['me'] as Map<String, dynamic>);
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_tokenKey, api.token!);
    notifyListeners();
  }

  Future<void> logout() => _clear();

  Future<void> _clear() async {
    api.token = null;
    me = null;
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove(_tokenKey);
    notifyListeners();
  }
}

/// Makes the Session available below it: `AppScope.of(context)`.
class AppScope extends InheritedNotifier<Session> {
  const AppScope({super.key, required Session session, required super.child}) : super(notifier: session);

  static Session of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<AppScope>()!.notifier!;

  /// For callbacks: reads the session without subscribing to changes.
  static Session read(BuildContext context) => context.getInheritedWidgetOfExactType<AppScope>()!.notifier!;
}

extension SessionContext on BuildContext {
  Api get api => AppScope.read(this).api;
}
