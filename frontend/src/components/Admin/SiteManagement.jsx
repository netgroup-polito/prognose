import React, { useContext } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Paper, Title } from '@mantine/core';
import SiteList from '../Site/SiteList';
import { AuthContext } from '../../context/AuthContext';
import { useSite } from '../../context/SiteContext';
import classes from './Admin.module.css';

const SiteManagement = () => {
  const { t } = useTranslation();
  const { isGlobalAdmin } = useContext(AuthContext);
  const { canManageSites } = useSite();

  return (
    <div className={classes.page}>
      <Title order={1} size="h2" mb="lg">
        {t('sites.management')}
      </Title>

      {!canManageSites() ? (
        <Alert color="red">{t('sites.noManagementPermissions')}</Alert>
      ) : (
        <>
          {!isGlobalAdmin() && (
            <Alert color="blue" variant="light" mb="lg">
              {t('sites.siteAdminLimitedPermissions')}
            </Alert>
          )}
          <Paper withBorder>
            <SiteList />
          </Paper>
        </>
      )}
    </div>
  );
};

export default SiteManagement;
