import React from 'react';

// Render errors must not expose exception text, which can contain private data.
export default class ErrorBoundary extends React.Component {
 constructor(props) {super(props);this.state={failed:false};}
 static getDerivedStateFromError() {return {failed:true};}
 render() {
  if(this.state.failed) return <main className="reset-page"><section className="panel" role="alert"><h1>Something went wrong</h1><p>This page could not be displayed. You can try again. If you were resetting a password, request a new reset link if needed.</p><button type="button" className="primary" onClick={()=>this.setState({failed:false})}>Try again</button><a href="/">Return to home</a></section></main>;
  return this.props.children;
 }
}
