import unittest

from pathlib import Path

from update_mabidata_from_pack import condition_descriptions, item_locale_score, pick_item_row, resolve_pack_file


class ItemSelectionTest(unittest.TestCase):
    def test_target_locale_beats_later_foreign_definition(self) -> None:
        rows = [
            {"Text_Name0": "default"},
            {"Locale": "china", "Text_Name0": "china"},
            {"Locale": "korea", "Text_Name0": "korea"},
        ]

        self.assertEqual(pick_item_row(rows, None, "china")["Text_Name0"], "china")

    def test_default_definition_beats_foreign_collision(self) -> None:
        rows = [
            {"Text_Name0": "Fresh Baristar Hat"},
            {"Locale": "korea", "Text_Name0": "Fresh Baristar Hat"},
        ]

        self.assertIs(pick_item_row(rows, {"unrelatedKoreaFeature"}, "china"), rows[0])

    def test_enabled_feature_beats_base_definition(self) -> None:
        rows = [
            {"Text_Name0": "base"},
            {"feature": "gfChinaUpdate", "Text_Name0": "updated"},
        ]

        self.assertIs(pick_item_row(rows, {"gfChinaUpdate"}, "china"), rows[1])

    def test_later_version_feature_beats_base_without_checklist_override(self) -> None:
        rows = [
            {"Text_Name0": "base"},
            {"feature": "gfOtherRegion", "Text_Name0": "updated"},
        ]

        self.assertIs(pick_item_row(rows, {"gfChinaUpdate"}, "china"), rows[1])

    def test_missing_localization_falls_back_within_same_locale(self) -> None:
        rows = [
            {"Text_Name0": "base", "Text_Name1": "localized"},
            {"feature": "gfUpdate", "Text_Name0": "updated", "Text_Name1": "missing"},
        ]

        self.assertIs(
            pick_item_row(rows, None, "china", lambda row: row["Text_Name1"] == "localized"),
            rows[0],
        )

    def test_exclusion_locale(self) -> None:
        self.assertEqual(item_locale_score("!korea", "china"), 1)
        self.assertIsNone(item_locale_score("!china", "china"))


class ConditionDescriptionTest(unittest.TestCase):
    def test_localizes_and_flattens_descriptions(self) -> None:
        rows = {
            "59": {"Description": "_LT[xml.charactercondition.7]"},
            "60": {"Description": "_LT[xml.charactercondition.8]"},
        }
        values = {"charactercondition": {7: "用魔法减少伤害。", 8: "第一行\\n第二行"}}

        self.assertEqual(
            condition_descriptions(rows, values),
            [(59, "用魔法减少伤害。"), (60, "第一行 第二行")],
        )

    def test_skips_conditions_without_a_description(self) -> None:
        rows = {
            "1": {},
            "2": {"Description": "_LT[xml.charactercondition.404]"},
        }

        self.assertEqual(condition_descriptions(rows, {"charactercondition": {}}), [])


class PackPathTest(unittest.TestCase):
    def test_strips_data_prefix_from_xml_asset_paths(self) -> None:
        pack_data = Path("data")
        resolved = resolve_pack_file(pack_data, r"data/gfx/image/gui_icon_skill_006.dds")
        self.assertEqual(resolved, Path("data") / "gfx" / "image" / "gui_icon_skill_006.dds")

    def test_keeps_paths_already_relative_to_data(self) -> None:
        pack_data = Path("data")
        resolved = resolve_pack_file(pack_data, "gfx/image/gui_icon_skill_006.dds")
        self.assertEqual(resolved, Path("data") / "gfx" / "image" / "gui_icon_skill_006.dds")


if __name__ == "__main__":
    unittest.main()
