import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Paper, Tabs } from '@mantine/core';
import { IconCategory, IconDeviceDesktop, IconReceipt, IconServer, IconUsers, IconWebhook } from '@tabler/icons-react';
import ResourceManagement from './ResourceManagement';
import UserManagement from './UserManagement';
import ResourceTypeManagement from './ResourceTypeManagement';
import AuditLogsManagement from './AuditLogsManagement';
import WebhookManagement from './WebhookManagement';
import IsoManagement from './IsoManagement';
import classes from './Admin.module.css';

const ADMIN_TABS = {
  RESOURCES: 'resources',
  RESOURCE_TYPES: 'resourceTypes',
  USERS: 'users',
  AUDIT_LOGS: 'auditLogs',
  OPERATING_SYSTEMS: 'operatingSystems',
  WEBHOOKS: 'webhooks'
};

const TAB_DEFINITIONS = [
  { value: ADMIN_TABS.RESOURCES, labelKey: 'adminPanel.resourceManagement', Icon: IconServer },
  { value: ADMIN_TABS.RESOURCE_TYPES, labelKey: 'adminPanel.resourceTypes', Icon: IconCategory },
  { value: ADMIN_TABS.USERS, labelKey: 'adminPanel.userManagement', Icon: IconUsers },
  { value: ADMIN_TABS.AUDIT_LOGS, labelKey: 'adminPanel.auditLogs', Icon: IconReceipt },
  { value: ADMIN_TABS.OPERATING_SYSTEMS, labelKey: 'adminPanel.isoManagement', Icon: IconDeviceDesktop },
  { value: ADMIN_TABS.WEBHOOKS, labelKey: 'adminPanel.webhooks', Icon: IconWebhook }
];

const AdminPanel = () => {
  const { t } = useTranslation();
  const [currentTab, setCurrentTab] = useState(ADMIN_TABS.RESOURCES);
  const [shouldOpenResourceTypeForm, setShouldOpenResourceTypeForm] = useState(false);

  const openNewResourceType = () => {
    setCurrentTab(ADMIN_TABS.RESOURCE_TYPES);
    setShouldOpenResourceTypeForm(true);
  };

  return (
    <div className={classes.page}>
      <Paper withBorder p="md">
        <Tabs value={currentTab} onChange={(tab) => tab && setCurrentTab(tab)} keepMounted={false}>
          <Tabs.List mb="lg">
            {TAB_DEFINITIONS.map(({ value, labelKey, Icon }) => (
              <Tabs.Tab key={value} value={value} leftSection={<Icon size={18} />}>
                {t(labelKey)}
              </Tabs.Tab>
            ))}
          </Tabs.List>

          <Tabs.Panel value={ADMIN_TABS.RESOURCES}>
            <ResourceManagement onSwitchToResourceType={openNewResourceType} />
          </Tabs.Panel>
          <Tabs.Panel value={ADMIN_TABS.RESOURCE_TYPES}>
            <ResourceTypeManagement
              openFormOnMount={shouldOpenResourceTypeForm}
              resetOpenFormFlag={() => setShouldOpenResourceTypeForm(false)}
            />
          </Tabs.Panel>
          <Tabs.Panel value={ADMIN_TABS.USERS}>
            <UserManagement />
          </Tabs.Panel>
          <Tabs.Panel value={ADMIN_TABS.AUDIT_LOGS}>
            <AuditLogsManagement />
          </Tabs.Panel>
          <Tabs.Panel value={ADMIN_TABS.OPERATING_SYSTEMS}>
            <IsoManagement />
          </Tabs.Panel>
          <Tabs.Panel value={ADMIN_TABS.WEBHOOKS}>
            <WebhookManagement />
          </Tabs.Panel>
        </Tabs>
      </Paper>
    </div>
  );
};

export default AdminPanel;
