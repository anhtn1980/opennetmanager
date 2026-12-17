import type { FeatureModule } from '../../app/features';
import { AccountMenu } from './AccountMenu';
import './auth.css';
import { ChangePasswordPage } from './ChangePasswordPage';
import { LoginPage } from './LoginPage';
import { SetupPage } from './SetupPage';
import { StepUpDialog } from './StepUpDialog';

const feature: FeatureModule = {
  pages: [
    { area: 'login', path: '/login', Component: LoginPage },
    { area: 'setup', path: '/setup', Component: SetupPage },
    { area: 'app', path: '/account/password', Component: ChangePasswordPage },
  ],
  TopBar: AccountMenu,
  Overlay: StepUpDialog,
};

export default feature;
