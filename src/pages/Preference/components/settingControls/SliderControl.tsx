import { Slider } from "antd";
import type { FC } from "react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { PreferenceSetting } from "../../types/preferences";
import { translatePreferenceNumberSuffix } from "../../utils/preferenceI18n";
import type { ControlProps } from "./types";

interface SliderControlProps extends ControlProps {
  setting: PreferenceSetting;
  value: number;
}

/**
 * 滑块设置控件：拖动时实时更新本地预览读数，松手后通过 `onChangeComplete` 落盘，
 * 避免拖动过程中频繁触发 Rust 写盘。
 */
const SliderControl: FC<SliderControlProps> = (props) => {
  const { t } = useTranslation("preferences");
  const { disabled, onChange, setting, value } = props;
  const control = setting.control.type === "slider" ? setting.control : null;
  const min = control?.min ?? 0;
  const max = control?.max ?? 100;
  const clampedValue = clampValue(value, min, max);
  const [draft, setDraft] = useState(clampedValue);

  useEffect(() => {
    setDraft(clampedValue);
  }, [clampedValue]);

  if (!control) return null;

  const suffix = translatePreferenceNumberSuffix(t, setting);

  const formatTooltip = (next?: number) => {
    const resolved = next ?? draft;

    return suffix ? `${resolved} ${suffix}` : `${resolved}`;
  };

  const handleChange = (next: number) => {
    setDraft(clampValue(next, min, max));
  };

  const handleChangeComplete = async (next: number) => {
    const normalized = clampValue(next, min, max);

    setDraft(normalized);
    await onChange(setting, normalized);
  };

  return (
    <div className="flex items-center gap-3">
      <div className="w-36">
        <Slider
          disabled={disabled}
          max={control.max}
          min={control.min}
          onChange={handleChange}
          onChangeComplete={handleChangeComplete}
          step={control.step}
          tooltip={{ formatter: formatTooltip }}
          value={draft}
        />
      </div>

      <span className="min-w-14 text-right font-mono text-ant-secondary text-xs tabular-nums">
        {suffix ? `${draft} ${suffix}` : draft}
      </span>
    </div>
  );
};

/**
 * 将数值夹在允许区间内，兼容旧配置文件里超出新滑块范围的历史值。
 */
function clampValue(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

export default SliderControl;
