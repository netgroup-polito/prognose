import React from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Group, Text, Tooltip } from '@mantine/core';
import { IconBrandGithub } from '@tabler/icons-react';
import packageInfo from '../../../package.json';
import classes from './Layout.module.css';

const PROJECT_REPOSITORY_URL = 'https://github.com/netgroup-polito/prognose';
const COPYRIGHT_YEAR = 2026;

const Footer = () => {
  const { t } = useTranslation();

  return (
    <footer className={classes.footer}>
      <Group className={classes.footerInner} gap="xs">
        <Text size="sm" c="dimmed">
          ©{COPYRIGHT_YEAR} {t('footer.copyrightHolder')}, {t('footer.project')} v{packageInfo.version}
        </Text>
        <Tooltip label={t('footer.repository')}>
          <ActionIcon
            component="a"
            href={PROJECT_REPOSITORY_URL}
            target="_blank"
            rel="noopener noreferrer"
            variant="subtle"
            color="gray"
            aria-label={t('footer.repository')}
          >
            <IconBrandGithub size={18} />
          </ActionIcon>
        </Tooltip>
      </Group>
    </footer>
  );
};

export default Footer;
