import pickle,pandas as pd
rows=pickle.load(open('grid.pkl','rb'))
print([k for k in rows[0] if k!='mon'])
df=pd.DataFrame([{k:v for k,v in r.items() if k not in('mon','months_oos')} for r in rows])
df['U']=df.U.astype(str)
pd.set_option('display.width',250); pd.set_option('display.max_rows',200)
df.to_pickle('grid_df.pkl')
