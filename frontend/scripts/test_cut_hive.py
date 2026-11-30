"""Source-art regression checks; run with python3 frontend/scripts/test_cut_hive.py.

These are dev-time checks, like cut-hive.py itself, and require Pillow.
Landmarks are original picture pixels on rims/casing lost by the old cuts.
"""
import importlib.util
import unittest
from pathlib import Path

from PIL import Image

spec = importlib.util.spec_from_file_location("cut_hive", Path(__file__).with_name("cut-hive.py"))
cut_hive = importlib.util.module_from_spec(spec)
spec.loader.exec_module(cut_hive)


class HiveCutsTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.source = Image.open(cut_hive.SRC).convert("RGB")
        cls.sprites = {name: Image.open(cut_hive.OUT / f"{name}.webp").convert("RGBA") for name in ("hub", "node")}

    def pixel(self, name, point):
        x0, y0, _, _ = cut_hive.CUTS[name]["box"]
        return self.sprites[name].getpixel((point[0] - x0, point[1] - y0))

    def test_restored_rims_and_dark_casing_are_opaque_original_pixels(self):
        landmarks = {
            "hub": [(1050, 352), (1010, 374), (1315, 371), (1348, 507), (1175, 639), (1145, 618)],
            "node": [(1070, 111), (1103, 100), (1041, 130), (1040, 219), (1114, 249), (1071, 157)],
        }
        for name, points in landmarks.items():
            for point in points:
                with self.subTest(sprite=name, point=point):
                    r, g, b, alpha = self.pixel(name, point)
                    self.assertEqual(alpha, 255, "casing must occlude animated cable light")
                    self.assertEqual((r, g, b), self.source.getpixel(point), "keep the original artwork and screen bevel")

    def test_crop_perimeters_are_transparent_and_dimensions_match_layout(self):
        for name, sprite in self.sprites.items():
            x0, y0, x1, y1 = cut_hive.CUTS[name]["box"]
            self.assertEqual(sprite.size, (x1 - x0, y1 - y0))
            alpha = sprite.getchannel("A")
            for edge in ((0, 0, sprite.width, 1), (0, sprite.height - 1, sprite.width, sprite.height),
                         (0, 0, 1, sprite.height), (sprite.width - 1, 0, sprite.width, sprite.height)):
                with self.subTest(sprite=name, edge=edge):
                    self.assertEqual(alpha.crop(edge).getextrema(), (0, 0), "an edge must not be clipped by its crop")

    def test_cables_and_background_outside_casing_are_removed(self):
        for name, points in {"hub": [(991, 570), (1270, 300), (1320, 620)], "node": [(1030, 100), (1193, 107), (1180, 256)]}.items():
            for point in points:
                with self.subTest(sprite=name, point=point):
                    self.assertEqual(self.pixel(name, point)[3], 0)

    def test_white_glyph_is_cleared_for_the_animated_agent_colour(self):
        for point in [(1089, 127), (1104, 135), (1089, 143), (1117, 145)]:
            with self.subTest(point=point):
                self.assertLess(max(self.pixel("node", point)[:3]), 90)

    def test_checked_in_sprites_reproduce_the_extraction(self):
        for name, actual in self.sprites.items():
            expected = getattr(cut_hive, name)(self.source)
            # WebP discards RGB under fully transparent pixels; compare visible
            # pixels plus alpha, which are what rendering and occlusion use.
            for actual_pixel, expected_pixel in zip(actual.getdata(), expected.getdata()):
                self.assertEqual(actual_pixel[3], expected_pixel[3])
                if expected_pixel[3]:
                    self.assertEqual(actual_pixel[:3], expected_pixel[:3])


if __name__ == "__main__":
    unittest.main()
