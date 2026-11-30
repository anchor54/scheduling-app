import 'dart:convert';

import 'package:http/http.dart' as http;

/// Base URL of the Go API. Override with --dart-define=API_URL=http://192.168.1.10:8080
/// (Android emulators reach the host machine at http://10.0.2.2:8080).
const apiUrl = String.fromEnvironment('API_URL', defaultValue: 'http://localhost:8080');

class ApiException implements Exception {
  ApiException(this.status, this.code, this.message);
  final int status;
  final String code; // e.g. paused, over_budget, slot_full — see backend/internal/api/api.go
  final String message;

  @override
  String toString() => message;
}

class Api {
  Api({String? baseUrl, http.Client? client})
      : baseUrl = baseUrl ?? apiUrl,
        _http = client ?? http.Client();

  final String baseUrl;
  final http.Client _http;
  String? token;

  Uri _uri(String path, [Map<String, String?>? query]) {
    final q = <String, String>{};
    query?.forEach((k, v) {
      if (v != null && v.isNotEmpty) q[k] = v;
    });
    return Uri.parse('$baseUrl/api/v1$path').replace(queryParameters: q.isEmpty ? null : q);
  }

  Map<String, String> get _headers => {
        'Content-Type': 'application/json',
        if (token != null) 'Authorization': 'Bearer $token',
      };

  Future<dynamic> get(String path, [Map<String, String?>? query]) =>
      _send(() => _http.get(_uri(path, query), headers: _headers));

  Future<dynamic> post(String path, [Object? body]) =>
      _send(() => _http.post(_uri(path), headers: _headers, body: jsonEncode(body ?? {})));

  Future<dynamic> patch(String path, Object body) =>
      _send(() => _http.patch(_uri(path), headers: _headers, body: jsonEncode(body)));

  Future<dynamic> put(String path, Object body) =>
      _send(() => _http.put(_uri(path), headers: _headers, body: jsonEncode(body)));

  Future<dynamic> _send(Future<http.Response> Function() call) async {
    http.Response res;
    try {
      res = await call().timeout(const Duration(seconds: 20));
    } catch (e) {
      throw ApiException(0, 'network', "Can't reach the studio server. Check your connection and try again.");
    }
    final body = res.body.isEmpty ? null : jsonDecode(utf8.decode(res.bodyBytes));
    if (res.statusCode >= 200 && res.statusCode < 300) return body;
    if (body is Map && body['message'] is String) {
      throw ApiException(res.statusCode, (body['error'] as String?) ?? 'error', body['message'] as String);
    }
    throw ApiException(res.statusCode, 'error', 'Something went wrong (${res.statusCode})');
  }
}
