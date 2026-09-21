import React from 'react';
import { createRoot } from 'react-dom/client';
import '@mantine/core/styles.css';
import App from './App';
import { NotificationProvider } from './context/NotificationContext';
import { AuthProvider } from './context/AuthContext';
import { ErrorProvider } from './context/ErrorContext';
import MantineThemeProvider from './theme/MantineThemeProvider';
import { SiteProvider } from './context/SiteContext';
import './i18n';

const root = createRoot(document.getElementById('root'));

root.render(
  <React.StrictMode>
    <ErrorProvider>
      <MantineThemeProvider>
        <AuthProvider>
          <SiteProvider>
            <NotificationProvider>
              <App />
            </NotificationProvider>
          </SiteProvider>
        </AuthProvider>
      </MantineThemeProvider>
    </ErrorProvider>
  </React.StrictMode>
);
