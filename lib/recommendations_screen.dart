import 'package:flutter/material.dart';

import 'core_bridge.dart';
import 'local_store.dart';
import 'remote_widgets.dart';
import 'widgets.dart';

class RecommendationsScreen extends StatelessWidget {
  const RecommendationsScreen({
    super.key,
    required this.repository,
    required this.store,
    this.embedded = false,
    this.gridKey,
    this.onExitLeft,
  });
  final AppRepository repository;
  final LocalStore store;
  final bool embedded;
  final GlobalKey<RemoteGridState>? gridKey;
  final VoidCallback? onExitLeft;

  @override
  Widget build(BuildContext context) {
    const content = StatusPanel(
      title: '推荐功能暂不可用',
      message: '当前版本已移除失效的红果站源，请使用首页分类浏览或搜索。',
    );
    if (embedded) return content;
    return Scaffold(
      appBar: AppBar(title: const Text('推荐')),
      body: content,
    );
  }
}
