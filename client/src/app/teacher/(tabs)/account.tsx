import { useState } from 'react';
import { View } from 'react-native';
import { useMe } from '@/lib/session';
import { space } from '@/lib/theme';
import { Row, Screen } from '@/ui';
import { DeleteAccount, DetailsForm, SignOut } from '@/ui/shared';

export default function Account() {
  const me = useMe();
  const [ask, setAsk] = useState<'signout' | 'delete' | null>(null);
  return (
    <Screen title={me.name} detail="Account">
      <DetailsForm />
      <View style={{ paddingTop: space.l }}>
        <Row title="Sign out" onPress={() => setAsk('signout')} />
        <Row title="Delete account" onPress={() => setAsk('delete')} last />
      </View>
      <SignOut open={ask === 'signout'} onClose={() => setAsk(null)} />
      <DeleteAccount open={ask === 'delete'} onClose={() => setAsk(null)} detail="The school keeps your past classes, without your name. This can't be undone." />
    </Screen>
  );
}
