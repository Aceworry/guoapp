import 'dart:convert';

import 'package:duanju_app/core_bridge.dart';
import 'package:duanju_app/local_profiles.dart';
import 'package:duanju_app/local_store.dart';
import 'package:duanju_app/models.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'fixtures.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const primary = FixtureRepository.free;
  const secondary = FixtureRepository.vip;

  test('active sources match the 8 verified playable sites', () async {
    SharedPreferences.setMockInitialValues({'source': 'fanguo'});
    final store = LocalStore(await SharedPreferences.getInstance());
    expect(SourceSite.values.map((s) => s.id).toSet(), {
      'maoguo',
      'fanguo',
      'heguo',
      'xingguo',
      'huangju',
      'huangguo-video',
      'huangguoai',
      'cloudfront',
    });
    expect(store.sources.length, 8);
    for (final retired in [
      'hongguo',
      'huangdou',
      'yeguo',
      'dsd',
      'sorani',
      'guipian',
      'hanxiaoquan',
      'yaguo',
      'guanguo',
      'huaguo',
      'niuguo',
      'wangguo',
      'faguo',
      'piguo',
      'wuguo',
    ]) {
      expect(SourceSite.isAvailable(retired), isFalse);
      expect(SourceSite.isKnown(retired), isFalse);
      expect(store.allowsSource(retired), isFalse);
    }
    expect(SourceSite.byId('dsd').id, SourceSite.defaultSite.id);
    expect(store.source, 'fanguo');
    store.dispose();
  });

  test('favorites and history survive backup restore across active sources', () async {
    final history = [
      for (final drama in [primary, secondary])
        WatchEntry(
          drama: drama,
          episode: 1,
          position: 12,
          duration: 60,
          updatedAt: DateTime(2026, 9, 19),
        ).toJson(),
    ];
    SharedPreferences.setMockInitialValues({
      'source': 'fanguo',
      'favorites': jsonEncode([primary.toJson(), secondary.toJson()]),
      'history': jsonEncode(history),
    });
    final store = LocalStore(await SharedPreferences.getInstance());
    expect(store.favorites.length, 2);
    expect(store.history.length, 2);
    await store.toggleFavorite(primary);
    final backup = await store.exportBackup();
    await store.importBackup(backup);
    expect(store.preferences.getString('source'), 'fanguo');
    expect(store.history, hasLength(2));
    expect(store.favorites.map((drama) => drama.id), [secondary.id]);
    store.dispose();
  });

  test('LocalProfile.fromJson filters retired source IDs gracefully', () {
    final profile = LocalProfile.fromJson({
      'id': 'viewer',
      'name': '旧用户',
      'admin': false,
      'sources': ['hongguo', 'maoguo', 'dsd', 'huangju', 'piguo'],
      'download': true,
      'salt': '',
      'pinHash': '',
    });
    expect(profile.sources, ['maoguo', 'huangju']);
    expect(profile.allows('maoguo'), isTrue);
    expect(profile.allows('hongguo'), isFalse);
  });

  test('background requests reject retired sources before native I/O', () async {
    final repository = NativeRepository(background: true);
    for (final source in ['hongguo', 'huangdou', 'dsd', 'unknown']) {
      final drama = Drama(id: '$source:123', source: source, title: '合成数据');
      final episode = Episode({'id': '1'}, 1);
      for (final request in [
        () => repository.catalog(source),
        () => repository.cached(source),
        () => repository.sourceStatus(source),
        () => repository.startSourceJob(source, 'update'),
        () => repository.cancelSourceJob(source),
        () => repository.detail(drama),
        () => repository.cover(drama),
        () => repository.resolve(drama, episode),
        () => repository.resolveOnline(drama, episode),
        () => repository.enqueueDownloads(DramaDetail(drama, [episode]), [episode]),
        () => repository.localPlayback(drama, episode),
      ]) {
        await expectLater(
          request(),
          throwsA(
            isA<AppFailure>().having(
              (error) => error.message,
              'message',
              '当前版本不包含此站源',
            ),
          ),
        );
      }
    }
  });
}
