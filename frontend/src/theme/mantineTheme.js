/**
 * The Mantine theme. Its blue follows the booking timeline, and dark surfaces match the
 * rest of the application so every page sits on the same ground.
 */
import { createTheme } from '@mantine/core';
import { IDENTIFIER_FONT_FAMILY } from './timelineTokens';

const INTERFACE_FONT_FAMILY = '"IBM Plex Sans", system-ui, -apple-system, "Segoe UI", sans-serif';

const CONTROL_SIZE = 'md';

const withSize = (size) => ({ defaultProps: { size } });

export const mantineTheme = createTheme({
  fontFamily: INTERFACE_FONT_FAMILY,
  fontFamilyMonospace: IDENTIFIER_FONT_FAMILY,
  headings: { fontFamily: INTERFACE_FONT_FAMILY, fontWeight: '600' },
  primaryColor: 'rack',
  primaryShade: { light: 7, dark: 6 },
  defaultRadius: 'sm',
  autoContrast: true,
  fontSizes: {
    xs: '0.8125rem',
    sm: '0.9375rem',
    md: '1.0625rem',
    lg: '1.1875rem',
    xl: '1.375rem'
  },
  lineHeights: {
    xs: '1.45',
    sm: '1.5',
    md: '1.55',
    lg: '1.55',
    xl: '1.5'
  },
  components: {
    ActionIcon: { defaultProps: { color: 'gray' } },
    Autocomplete: withSize(CONTROL_SIZE),
    Badge: {
      defaultProps: { radius: 'sm', tt: 'none', fw: 600 },
      vars: () => ({
        root: {
          '--badge-fz': 'var(--mantine-font-size-xs)',
          '--badge-height': 'auto',
          '--badge-lh': '1.5',
          '--badge-padding-x': '0.625rem'
        }
      })
    },
    Button: withSize(CONTROL_SIZE),
    ColorInput: withSize(CONTROL_SIZE),
    MultiSelect: withSize(CONTROL_SIZE),
    NumberInput: withSize(CONTROL_SIZE),
    PasswordInput: withSize(CONTROL_SIZE),
    SegmentedControl: withSize(CONTROL_SIZE),
    Select: withSize(CONTROL_SIZE),
    Switch: withSize(CONTROL_SIZE),
    Textarea: withSize(CONTROL_SIZE),
    TextInput: withSize(CONTROL_SIZE),
    Tooltip: { defaultProps: { fz: 'sm' } }
  },
  colors: {
    rack: [
      '#E8F0FA',
      '#D0E0F3',
      '#A3C3E8',
      '#73A4DC',
      '#5B9BD8',
      '#3F7FC0',
      '#2C68A8',
      '#1B4F8C',
      '#153F70',
      '#0E2F54'
    ],
    dark: [
      '#E8EAED',
      '#C4C9D0',
      '#98A1AE',
      '#6B7280',
      '#3C424B',
      '#2A2E35',
      '#24272C',
      '#1E1E1E',
      '#181818',
      '#121212'
    ]
  }
});
