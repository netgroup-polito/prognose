import React from 'react';
import { AppShell } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import AppHeader from './AppHeader';
import Sidebar from './Sidebar';
import Footer from './Footer';
import classes from './Layout.module.css';

const HEADER_HEIGHT = 56;

const MainLayout = ({ children, currentSection, onSectionChange }) => {
  const [isNavigationOpen, navigation] = useDisclosure(false);

  const handleSectionChange = (section) => {
    onSectionChange(section);
    navigation.close();
  };

  return (
    <AppShell header={{ height: HEADER_HEIGHT }} padding={0}>
      <AppShell.Header>
        <AppHeader isNavigationOpen={isNavigationOpen} onMenuClick={navigation.toggle} />
      </AppShell.Header>

      <Sidebar
        open={isNavigationOpen}
        onClose={navigation.close}
        currentSection={currentSection}
        onSectionChange={handleSectionChange}
      />

      <AppShell.Main className={classes.main}>
        <div className={classes.content}>{children}</div>
        <Footer />
      </AppShell.Main>
    </AppShell>
  );
};

export default MainLayout;
