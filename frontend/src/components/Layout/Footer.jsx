import React from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Anchor, Text, Tooltip } from '@mantine/core';
import { IconInfoCircle } from '@tabler/icons-react';
import packageInfo from '../../../package.json';
import classes from './Layout.module.css';

const PROJECT_REPOSITORY_URL = 'https://github.com/netgroup-polito/prognose';
const COPYRIGHT_YEAR = 2026;

const Footer = () => {
  const { t } = useTranslation();

  return (
    <footer className={classes.footer}>
      <div className={classes.footerInner}>
        <Text size="sm" c="dimmed">
          © {COPYRIGHT_YEAR} {t('footer.copyrightHolder')} ·{' '}
          <Anchor
            href={PROJECT_REPOSITORY_URL}
            target="_blank"
            rel="noopener noreferrer"
            size="sm"
            className={classes.footerLink}
          >
            {t('footer.project')}
          </Anchor>{' '}
          · v{packageInfo.version}
        </Text>

        <Tooltip label={t('footer.systemInfo')}>
          <ActionIcon variant="subtle" color="gray" aria-label={t('footer.systemInfo')}>
            <IconInfoCircle size={18} />
          </ActionIcon>
        </Tooltip>
      </div>
    </footer>
  );
};

export default Footer;
