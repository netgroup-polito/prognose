import { useComputedColorScheme, useMantineTheme } from '@mantine/core';

/**
 * Gets concrete colours for charts, which draw SVG attributes and cannot read CSS variables.
 * @returns {{primary: string, active: string, maintenance: string, unavailable: string, grid: string, text: string}}
 * Hexadecimal colours matching the active colour scheme
 */
const useChartColors = () => {
  const theme = useMantineTheme();
  const isDark = useComputedColorScheme('light') === 'dark';
  const shade = isDark ? 6 : 7;
  return {
    primary: theme.colors.rack[shade],
    active: theme.colors.teal[shade],
    maintenance: theme.colors.yellow[shade],
    unavailable: theme.colors.red[shade],
    grid: isDark ? theme.colors.dark[4] : theme.colors.gray[3],
    text: isDark ? theme.colors.dark[1] : theme.colors.gray[7]
  };
};

export default useChartColors;
