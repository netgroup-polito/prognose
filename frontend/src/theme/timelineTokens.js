export const IDENTIFIER_FONT_FAMILY = '"IBM Plex Mono", ui-monospace, "SF Mono", Menlo, monospace';

/**
 * Surfaces and rules follow Mantine, so the timeline sits on the same ground as every other
 * page. Only the colours that carry booking state are set here.
 */
const sharedColors = {
  ground: 'light-dark(var(--mantine-color-gray-0), var(--mantine-color-dark-8))',
  rail: 'var(--mantine-color-default-border)',
  railStrong: 'light-dark(var(--mantine-color-gray-4), var(--mantine-color-dark-4))',
  ink: 'var(--mantine-color-text)',
  inkMuted: 'var(--mantine-color-dimmed)',
  surface: 'var(--mantine-color-body)'
};

const lightColors = {
  mine: '#1B4F8C',
  mineText: '#FFFFFF',
  busy: '#9AA4B2',
  busyText: '#171B21',
  inherited: 'rgba(23, 27, 33, 0.10)',
  down: '#B26A00',
  ready: '#166534',
  outsideHours: 'rgba(23, 27, 33, 0.04)',
  today: 'rgba(27, 79, 140, 0.06)',
  now: '#C62828'
};

const darkColors = {
  mine: '#3F7FC0',
  mineText: '#F2F6FB',
  busy: '#59626F',
  busyText: '#E8EAED',
  inherited: 'rgba(232, 234, 237, 0.10)',
  down: '#D08A2C',
  ready: '#4ADE80',
  outsideHours: 'rgba(232, 234, 237, 0.05)',
  today: 'rgba(91, 155, 216, 0.10)',
  now: '#EF5350'
};

const toVariableName = (role) => `--timeline-${role.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`)}`;

const toVariables = (colors) =>
  Object.fromEntries(Object.entries(colors).map(([role, value]) => [toVariableName(role), value]));

/**
 * CSS variables holding the timeline colours for each colour scheme, ready for Mantine's
 * CSS variables resolver.
 */
export const timelineCssVariables = {
  shared: toVariables(sharedColors),
  light: toVariables(lightColors),
  dark: toVariables(darkColors)
};
