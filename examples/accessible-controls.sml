<screen name="controls" version="3">
  <text>Focus: {{ui.focus}}</text>
  <button id="retry" label="Retry" action="app.retry"/>
  <button id="save" label="Save" action="app.save" enabled-when="app.ready"/>
  <if field="app.ready" equals="false">
    <text>Save needs a link.</text>
  </if>
</screen>
