import type { FeatureModule } from '../../app/features';
import { InventoryPage } from './InventoryPage';

const feature: FeatureModule = {
  pages: [{ area: 'app', path: '/inventory', Component: InventoryPage }],
};

export default feature;
