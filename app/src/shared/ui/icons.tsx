import type { ReactNode } from 'react';
import Svg, { Circle, Path } from 'react-native-svg';

export interface IconProps {
  color: string;
  size?: number;
}

function Icon({
  color,
  size = 20,
  children,
}: IconProps & { children: ReactNode }) {
  return (
    <Svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="none"
      stroke={color}
      strokeWidth={1.5}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {children}
    </Svg>
  );
}

export function ErrorIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <Circle cx={8} cy={8} r={6.25} />
      <Path d="M8 4.75v3.75M8 11.25v.01" />
    </Icon>
  );
}

export function EyeIcon({ off, ...props }: IconProps & { off?: boolean }) {
  return (
    <Icon {...props}>
      <Path d="M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8z" />
      <Circle cx={8} cy={8} r={2} />
      {off && <Path d="M2.5 13.5l11-11" />}
    </Icon>
  );
}

export function BackIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <Path d="M10 3L5 8l5 5" />
    </Icon>
  );
}

export function SendIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <Path d="M8 13V3M3.75 7.25L8 3l4.25 4.25" />
    </Icon>
  );
}

export function MicIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <Path d="M8 1.75a2 2 0 0 1 2 2V8a2 2 0 0 1-4 0V3.75a2 2 0 0 1 2-2z" />
      <Path d="M3.5 7.5V8a4.5 4.5 0 0 0 9 0v-.5M8 12.5v1.75" />
    </Icon>
  );
}

export function HistoryIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <Path d="M2.5 3.5h11v7.5H7l-3 2.5V11H2.5z" />
      <Path d="M5.25 6.25h5.5M5.25 8.5h3.5" />
    </Icon>
  );
}

export function SettingsIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <Path d="M2 5h6.5M12 5h2M2 11h2M7.5 11H14" />
      <Circle cx={10.25} cy={5} r={1.75} />
      <Circle cx={5.75} cy={11} r={1.75} />
    </Icon>
  );
}

export function CloseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <Path d="M4 4l8 8M12 4l-8 8" />
    </Icon>
  );
}
