import React from 'react';
import { MantineProvider, localStorageColorSchemeManager } from '@mantine/core';
import { mantineTheme } from './mantineTheme';
import { timelineCssVariables } from './timelineTokens';

const colorSchemeManager = localStorageColorSchemeManager({ key: 'themeMode' });

const resolveCssVariables = () => ({
  variables: timelineCssVariables.shared,
  light: timelineCssVariables.light,
  dark: {
    ...timelineCssVariables.dark,
    '--mantine-color-anchor': 'var(--mantine-color-rack-3)'
  }
});

const MantineThemeProvider = ({ children }) => (
  <MantineProvider
    theme={mantineTheme}
    defaultColorScheme="auto"
    colorSchemeManager={colorSchemeManager}
    cssVariablesResolver={resolveCssVariables}
  >
    {children}
  </MantineProvider>
);

export default MantineThemeProvider;
