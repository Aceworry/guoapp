import 'package:duanju_app/danmaku_controller.dart';
import 'package:duanju_app/danmaku_overlay.dart';
import 'package:duanju_app/player_menu.dart';
import 'package:duanju_app/playback_preferences.dart';
import 'package:duanju_app/television_controls.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'danmaku_fixtures.dart';
import 'danmaku_test.dart' show danmakuPlan, updateDanmaku, flushDanmaku;

void main() {
  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 15; i++) {
      await tester.pump(const Duration(milliseconds: 20));
    }
  }

  testWidgets(
    'danmaku uses continuous linear motion and synchronizes pause, buffering, speed and seek',
    (tester) async {
      var now = DateTime(2026);
      final controller = DanmakuController(
        DanmakuFixtureRepository(),
        now: () => now,
      )..setPlan(danmakuPlan);
      addTearDown(controller.dispose);
      updateDanmaku(controller);
      await flushDanmaku();
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Center(
              child: SizedBox(
                width: 400,
                height: 300,
                child: DanmakuOverlay(
                  controller: controller,
                  aspectRatio: 4 / 3,
                ),
              ),
            ),
          ),
        ),
      );
      await tester.pump();
      double x() => tester
          .widget<Transform>(
            find.byKey(const ValueKey('danmaku-motion-1001-0')),
          )
          .transform
          .storage[12];
      final start = x();
      now = now.add(const Duration(seconds: 2));
      await tester.pump(const Duration(seconds: 2));
      final afterTwo = x();
      expect(afterTwo, lessThan(start));
      final travel = (start - afterTwo) * 4;
      updateDanmaku(controller, position: 2000, playing: false);
      await tester.pump();
      final paused = x();
      now = now.add(const Duration(seconds: 2));
      await tester.pump(const Duration(seconds: 2));
      expect(x(), closeTo(paused, .01));
      updateDanmaku(controller, position: 2000, speed: 2);
      await tester.pump();
      now = now.add(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      expect(x(), closeTo(start - travel * .5, .1));
      updateDanmaku(controller, position: 4000, speed: 2, buffering: true);
      await tester.pump();
      final buffered = x();
      now = now.add(const Duration(seconds: 2));
      await tester.pump(const Duration(seconds: 2));
      expect(x(), closeTo(buffered, .01));
      controller.beginSeek();
      await tester.pump();
      expect(find.text('合成弹幕 1001'), findsNothing);
      controller.endSeek(const Duration(seconds: 6));
      await tester.pump();
      expect(x(), closeTo(start - travel * .75, .1));
      controller.setEnabled(false);
      await tester.pump();
      expect(find.text('合成弹幕 1001'), findsNothing);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets(
    'large text settings and TV controls expose the danmaku preference',
    (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(360, 640);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetPhysicalSize);
      PlaybackPreferences? chosen;
      await tester.pumpWidget(
        MaterialApp(
          home: MediaQuery(
            data: const MediaQueryData(
              size: Size(360, 640),
              textScaler: TextScaler.linear(1.8),
            ),
            child: Scaffold(
              body: PlayerMenu(
                section: PlayerMenuSection.settings,
                episodes: const [],
                currentIndex: 0,
                preferences: const PlaybackPreferences(),
                qualities: const [1080, 720],
                actualQuality: 1080,
                local: false,
                favorite: false,
                mobile: true,
                showDanmaku: true,
                danmakuStatus: '这段暂无弹幕',
                onEpisode: (_) {},
                onFavorite: () async {},
                onPreferences: (value) async {
                  chosen = value;
                },
              ),
            ),
          ),
        ),
      );
      await tester.ensureVisible(
        find.byKey(const ValueKey('player-danmaku-enabled')),
      );
      await tester.tap(find.byKey(const ValueKey('player-danmaku-enabled')));
      await settle(tester);
      expect(chosen?.danmaku, isFalse);
      expect(tester.takeException(), isNull);
      TelevisionPlaybackSetting? selected;
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Builder(
              builder: (context) => TextButton(
                onPressed: () async {
                  selected = await showDialog<TelevisionPlaybackSetting>(
                    context: context,
                    builder: (_) => TelevisionSettingsDialog(
                      speed: 1,
                      quality: 0,
                      qualities: const [],
                      favorite: false,
                      onFavorite: () {},
                      showDanmaku: true,
                      danmaku: true,
                      danmakuStatus: '这段暂无弹幕',
                    ),
                  );
                },
                child: const Text('打开电视设置'),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('打开电视设置'));
      await settle(tester);
      await tester.ensureVisible(
        find.byKey(const ValueKey('tv-danmaku-enabled')),
      );
      await tester.tap(find.byKey(const ValueKey('tv-danmaku-enabled')));
      await settle(tester);
      expect(selected?.danmaku, isFalse);
      expect(tester.takeException(), isNull);
    },
  );
}
